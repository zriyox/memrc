"""Controller for paid trials: opens the gate, sends one step at a time to the
trial host and keeps every row. It stops the moment the ledger does."""
import json
from pathlib import Path
import re
import secrets
import subprocess
import sys
import threading

sys.path.insert(0, str(Path(__file__).resolve().parent))
import recall_eval
from budget import Batch
from gate import gate, provider
from scenarios import plan

MODEL = "gpt-6.2-sol"
PAIRS = {"w0": "memrc W1.md", "w1": "memrc W1.md", "g1": "memrc-g1 SKILL.md", "g2": "memrc-g2 G2.md"}
KEYS = ("input_tokens", "cached_input_tokens", "output_tokens", "reasoning_output_tokens")


def seed_for(step: dict, done: dict):
    """A step with a source starts from what that step's agent really left behind."""
    if step["source"] is None:
        return [dict(title=title, summary=summary, body=body, quote=quote, kind="project")
                | {"global": False} for title, summary, body, quote in step["seed"]]
    source = done.get(step["source"])
    if source is None or "after" not in source:
        return None
    return [dict(title=row["title"], summary=row["summary"] or "", body=row["body"] or "",
                 quote=row["quote"] or "", kind=row["kind"]) | {"global": row["project_id"] is None}
            for row in source["after"] if row["state"] != "archived"]


def order(arms: list, wanted: list) -> list:
    if wanted[0].startswith("ask:"):  # ask:<results.jsonl of an earlier recall batch>
        pool = recall_eval.asks([json.loads(line) for line in Path(wanted[0][4:]).read_text().splitlines() if line.strip()])
        wanted = ["recall"]
    elif wanted[0].startswith("write:"):  # write:<the same>: only the dialogs the old arm finished there
        rows = [json.loads(line) for line in Path(wanted[0][6:]).read_text().splitlines() if line.strip()]
        pool = [step for step in recall_eval.steps() if step["id"] in recall_eval.written_by(rows, "w0")]
        wanted = ["recall"]
    else:
        pool = recall_eval.steps() if wanted == ["recall"] else plan()
    steps = [step for name in wanted for step in pool
             if name == "recall" or step["id"] == name or step["id"].startswith(name + ".")]
    if not steps or any(arm not in PAIRS for arm in arms):
        raise ValueError("Nothing to run")
    return [(arm, step) for step in steps for arm in arms]


def dispatch(host: str, remote: str, arm: str, tunnel: str, port: int, row: dict) -> dict:
    command = f"cd {remote} && /opt/homebrew/bin/python3 -I -B live_step.py {PAIRS[arm]} {arm} {port}"
    result = subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "ExitOnForwardFailure=yes", "-o", "ConnectTimeout=10",
                             "-R", tunnel, host, command], input=json.dumps(row), capture_output=True,
                            text=True, timeout=300)
    try:
        return json.loads(result.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        return dict(error="no_result", detail=result.stderr[-300:])


def run(host, remote, out: Path, arms, wanted, tokens, requests, output_limit, connect, headers) -> dict:
    batch = Batch(out / "ledger.jsonl", tokens=tokens, requests=requests)
    server = gate(batch, MODEL, output_limit, connect, headers)
    worker = threading.Thread(target=server.serve_forever, args=(0.05,))
    worker.start()
    port = 30000 + secrets.randbelow(26000)
    tunnel = f"127.0.0.1:{port}:127.0.0.1:{server.server_port}"
    done, count = {arm: {} for arm in arms}, 0
    try:
        with open(out / "results.jsonl", "x") as results:
            for arm, step in order(arms, wanted):
                seed = seed_for(step, done[arm])
                spent = dict(batch.total)
                if seed is None:
                    row = dict(error="source_missing")
                else:
                    row = dispatch(host, remote, arm, tunnel, port, dict(id=step["id"], prompt=step["prompt"], seed=seed))
                charged = {key: batch.total[key] - spent[key] for key in KEYS}
                row.update(id=step["id"], arm=arm, role=step["role"], charged=charged,
                           usage_matches=row.get("usage") is not None
                           and all(row["usage"].get(key) == charged[key] for key in KEYS))
                done[arm][step["id"]] = row
                print(json.dumps(row, ensure_ascii=False), file=results, flush=True)
                count += 1
                if batch.closed or batch.pending:
                    break
    finally:
        server.shutdown()
        worker.join()
        server.server_close()
    return dict(rows=count, requests=batch.count, tokens=batch.total["input_tokens"] + batch.total["output_tokens"],
                usage=batch.total, stopped=batch.closed or bool(batch.pending))


if __name__ == "__main__":
    host, remote, folder, arms, wanted, tokens, requests, output_limit = sys.argv[1:]
    if not re.fullmatch(r"/private/tmp/memrc-live\.[A-Za-z0-9]{8}", remote):
        sys.exit("unexpected remote folder")
    connect, headers = provider()
    print(json.dumps(run(host, remote, Path(folder), arms.split(","), wanted.split(","), int(tokens),
                         int(requests), int(output_limit), connect, headers)))
