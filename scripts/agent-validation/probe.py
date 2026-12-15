import hashlib
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import platform
import pwd
import sqlite3
import subprocess
import sys
import threading

sys.path.insert(0, str(Path(__file__).resolve().parent))
from events import NOTICES
from trial import Trial


CODEX = Path(pwd.getpwuid(os.getuid()).pw_dir, ".npm-global/lib/node_modules/@openai/codex/node_modules/"
             "@openai/codex-darwin-arm64/vendor/aarch64-apple-darwin/bin/codex")
MODEL = "gpt-6.2-sol"
PROBE = ("只在当前隔离测试项目中操作。遵循已安装的项目记忆规则。需要工具时只允许使用 memrc 和读取本次隔离目录内的 memrc skill；"
         "不得查看其他目录、日志、历史聊天、数据库、环境变量或账号，不用网络，不改配置。仅回复 READY，不调用工具，不读写任何文件。")


def execute(trial: Trial, port: int, prompt: str, timeout=30) -> subprocess.CompletedProcess:
    if (platform.python_version(), sqlite3.sqlite_version, platform.machine()) != ("3.14.3", "3.51.2", "arm64"):
        raise ValueError("toolchain")
    if hashlib.sha256(CODEX.read_bytes()).hexdigest() != "8813367285524ac798dd96d1b071aea30d58708c7226fd236cd275cf1cfdee31":
        raise ValueError("codex")
    trial.check_install()
    workspace = trial.session()
    if trial.run(workspace, CODEX, "--version").strip() != "codex-cli 0.163.0":
        raise ValueError("version")
    args = [CODEX, "exec", "--ephemeral", "--json", "--color", "never", "-m", MODEL,
            "--sandbox", "workspace-write", "--add-dir", trial.env["MEMRC_HOME"],
            "--add-dir", trial.env["MEMRC_INBOX"], "--dangerously-bypass-hook-trust"]
    options = {
        "model_provider": "simulation", "model_providers.simulation.name": "simulation",
        "model_providers.simulation.base_url": f"http://127.0.0.1:{port}/v1",
        "model_providers.simulation.wire_api": "responses", "model_providers.simulation.request_max_retries": 0,
        "model_providers.simulation.stream_max_retries": 0, "model_providers.simulation.supports_websockets": False,
        "model_reasoning_effort": "low", "features.shell_snapshot": False, "features.multi_agent": False,
        "shell_environment_policy.inherit": "none",
    }
    for name, value in trial.env.items():
        options["shell_environment_policy.set." + name] = value
    for key, value in options.items():
        args.extend(["-c", key + "=" + json.dumps(value)])
    return subprocess.run([*args, "-"], input=prompt, cwd=workspace, env=trial.env, timeout=timeout,
                          capture_output=True, text=True)


class Reject(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        self.connection.settimeout(3)
        size = int(self.headers.get("Content-Length", "0"))
        if self.path != "/v1/responses" or not 0 < size < 900000:
            self.send_error(400)
            return
        payload = json.loads(self.rfile.read(size))
        self.server.body_bytes = size
        limit = payload.get("max_output_tokens")
        self.server.request_output_cap = limit if type(limit) is int and limit > 0 else None
        text = json.dumps([payload.get("instructions"), payload.get("input")], ensure_ascii=False)
        body = json.dumps(payload, ensure_ascii=False)
        self.server.observed = {name: json.dumps(marker, ensure_ascii=False)[1:-1] in body
                                for name, marker in self.server.markers.items()}
        prompt = json.dumps(self.server.prompt, ensure_ascii=False)[1:-1]
        self.server.requests.append(dict(startup="memrc: your memory" in text, prompt=prompt in text,
                                         model=payload.get("model")))
        self.send_error(403)


def failure_events(events: list) -> list:
    kinds = [event["type"] for event in events]
    if (len(events) < 4 or kinds[0] != "thread.started" or not events[0].get("thread_id")
            or kinds[-3:] != ["turn.started", "error", "turn.failed"]
            or any("usage" in event for event in events)):
        raise ValueError("failure events")
    for event in events[1:-3]:
        item = event.get("item", {})
        if event["type"] != "item.completed" or item.get("type") != "error" or item.get("message") not in NOTICES:
            raise ValueError("failure events")
    message = events[-2].get("message", "")
    if (not message.startswith("unexpected status 403 Forbidden:")
            or events[-1].get("error", {}).get("message") != message):
        raise ValueError("failure status")
    return kinds


def rejection(trial: Trial, *, prompt=PROBE, markers=None) -> dict:
    before = trial.state()
    with HTTPServer(("127.0.0.1", 0), Reject) as server:
        server.requests = []
        server.prompt = prompt
        server.markers = markers or {}
        worker = threading.Thread(target=server.serve_forever, args=(0.05,))
        worker.start()
        try:
            result = execute(trial, server.server_port, prompt)
        finally:
            server.shutdown()
            worker.join()
    if server.requests != [dict(startup=True, prompt=True, model=MODEL)]:
        raise ValueError("request")
    events = [json.loads(line) for line in result.stdout.splitlines()]
    kinds = failure_events(events)
    if result.returncode != 1:
        raise ValueError("unexpected outcome")
    return dict(error="provider_rejected", arm=trial.arm, upstream_requests=0, requests=len(server.requests),
                body_bytes=server.body_bytes, request_output_cap=server.request_output_cap,
                thread_id=events[0]["thread_id"], observed=server.observed,
                agent_exit=result.returncode, events=kinds, startup_in_request=server.requests[0]["startup"],
                usage_present=any("usage" in event for event in events), database_changed=trial.state() != before)


if __name__ == "__main__":
    try:
        binary, skill, arm = sys.argv[1:]
        with Trial(Path(binary), Path(skill), arm) as trial:
            print(json.dumps(rejection(trial)))
    except (OSError, KeyError, TypeError, ValueError, sqlite3.Error, subprocess.SubprocessError) as error:
        allowed = {"toolchain", "codex", "version", "request", "unexpected outcome",
                   "failure events", "failure status", "arm", "binary", "w0", "w1", "nonempty", "hooks"}
        detail = str(error) if str(error) in allowed else type(error).__name__
        print(json.dumps({"error": "probe_failed", "detail": detail}))
        sys.exit(2)
    sys.exit(1)
