import hashlib
import json
import os
from pathlib import Path
import platform
import sqlite3
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[2]
REVISION = "91d5f423bf7c5e4785ed774f773d329ca3eba23a"
PINS = {
    "binary": "19bd33d09fde4d3d0672231f5f45bb2f0ed7380d1487efb55d83c1f197f36cde",
    "w0": "096c79b03368e02245a1b426592bd9c99b4dcdd74dd3a6c5cd4ed6917918456e",
    "w1": "649f60595452f9aa12f6a1db23c9c76d2b51897a8d269f8a3ae1602fc78f8c05",
    "locomo": "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4",
    "smoke": "61115602ef444c06b67fbd764410fde7aa17dee6249f6dd0056b0e328ded83ed",
    "tokenizer": "9ca95aad3c36db42d478b237d70a49a2b8693785a050d00407d3d586fde7c7a8",
    "base64": "829eadd8a1a441d25be0cb93b00e16a0d0c20fd294db95d8f2ed87e6954b7182",
}
ARTIFACTS = {
    **PINS,
    "g1_binary": "33521ee79047e1515003788ea53d3dbe47c1823e47658b05499e7e6734575c85",
    "g1": "13445a3249ba148413ff7cbd1f9187eeebf5cb8f6a715b1b7da816c874fe7723",
    "g2_binary": "cc9b6713723bfad2d39712f5ed0758a584e065fb1aa12840f2afa4755edf9d26",
    "g2": "5f57887778fe6c96fc151f3240f2906a572ffd60e45c7f087a0d1ce2be861173",
}


def pinned(name: str, data: bytes) -> bytes:
    if hashlib.sha256(data).hexdigest() != ARTIFACTS[name]:
        raise ValueError(name)
    return data


def prompts() -> dict:
    fixture = json.loads(pinned("smoke", Path(__file__).with_name("smoke.json").read_bytes()))
    prefix = fixture.pop("prefix")
    fixture["blank"] = fixture["reader"]
    return {stage: prefix + text for stage, text in fixture.items()}


def verify(binary: Path, dataset: Path, tokenizer: Path, skill: Path) -> dict:
    pinned("binary", binary.read_bytes())
    pinned("w1", skill.read_bytes())
    pinned("tokenizer", tokenizer.read_bytes())
    data = json.loads(pinned("locomo", dataset.read_bytes()))
    categories = [question["category"] for row in data for question in row["qa"]]
    hashes = {stage: hashlib.sha256(text.encode()).hexdigest() for stage, text in prompts().items()}
    with tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve()) as home:
        def run(*args):
            return subprocess.run(args, cwd=ROOT, check=True, capture_output=True, timeout=20,
                                  env={"PATH": os.environ["PATH"], "HOME": home,
                                       "GIT_CONFIG_NOSYSTEM": "1"}).stdout

        pinned("w0", run("git", "show", REVISION + ":skills/memrc/SKILL.md"))
        tools = [platform.python_version(), sqlite3.sqlite_version, run("go", "version").decode().strip(),
                 run("node", "-v").decode().strip(), run("git", "--version").decode().strip()]
        if tools != ["3.15.2", "3.55.0", "go version go1.27.3 darwin/arm64",
                     "v22.23.4", "git version 2.50.1 (Apple Git-155)"]:
            raise ValueError("Toolchain drift")
        resolve = "console.log(require('module').createRequire(process.argv[1]).resolve('base64-js'))"
        dependency = Path(run("node", "-e", resolve, tokenizer).decode().strip())
        pinned("base64", dependency.read_bytes())
        probe = """const codec = require(process.argv[1]).getEncoding("o200k_base");
                   console.log(codec.encode("Orchid 砾舟 JSONB，旧库不迁移。").length)"""
        count = int(run("node", "-e", probe, tokenizer))
        if count != 15:
            raise ValueError("Tokenizer drift")
    return dict(revision=REVISION, sha256=PINS, prompts=hashes, tools=tools,
                model="gpt-6.2-sol", reasoning="low", sampling_seed=None, bootstrap_seed=20261212,
                tokenizer=dict(encoding="o200k_base", implementation="js-tiktoken@1.0.21", probe_tokens=count),
                samples=dict(conversations=len(data), ordinary=len(categories) - categories.count(5),
                             abstention=categories.count(5)))


if __name__ == "__main__":
    try:
        print(json.dumps(verify(*(Path(arg).resolve(strict=True) for arg in sys.argv[1:]))))
    except (OSError, KeyError, TypeError, ValueError, subprocess.SubprocessError) as error:
        allowed = {*PINS, "Toolchain drift", "Tokenizer drift"}
        detail = str(error) if str(error) in allowed else type(error).__name__
        print(json.dumps({"error": "baseline_mismatch", "detail": detail}))
        sys.exit(1)
