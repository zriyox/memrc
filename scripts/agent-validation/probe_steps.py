import hashlib
import json
from pathlib import Path
import re
import sqlite3
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
from evidence import checkpoint, delta
from handoff import isolated_pair
from probe import rejection


def run_step(binary, skill, arm, row):
    if set(row) != {"id", "prompt", "seed"} or not re.fullmatch(r"[A-Za-z0-9.]{1,32}", row["id"]):
        raise ValueError("Unexpected input")
    prompt, seed = row["prompt"], row["seed"]
    if not isinstance(prompt, str) or not prompt.strip() or not isinstance(seed, list) or len(seed) > 26:
        raise ValueError("Invalid input")

    def prepare(trial):
        folder = trial.session()
        before = checkpoint(trial)
        for title, summary, body, quote in seed:
            trial.run(folder, "memrc", "add", "--new", "--kind", "project", "--title", title,
                      "--summary", summary, "--body", body, "--quote", quote)
        log = delta(before, checkpoint(trial))
        if log["actions"] != ["add"] * len(seed) or len(log["changes"]) != len(seed) or log["reads"]:
            raise ValueError("Incomplete seed")

    def observe(trial):
        before = checkpoint(trial)
        records = before["memories"]
        actual = [[item[field] or "" for field in ("title", "summary", "body", "quote")] for item in records]
        if actual != seed or before["events"] or before["reads"] or any(item["uses"] for item in records):
            raise ValueError("Contaminated trial")
        markers = {f"{index}.{field}": item[field] for index, item in enumerate(records)
                   for field in ("title", "summary", "body", "quote") if item[field] and item[field] not in prompt}
        result = rejection(trial, prompt=prompt, markers=markers)
        evidence = delta(before, checkpoint(trial))
        if result["database_changed"] or any(evidence.values()):
            raise ValueError("Unexpected tool activity")
        trial.check_install()
        installed = trial.root / "codex/skills/memrc/SKILL.md"
        return dict(result, **evidence, id=row["id"], size=len(records), scored_turns=0,
                    binary_sha256=hashlib.sha256(trial.installed.read_bytes()).hexdigest(),
                    skill_sha256=hashlib.sha256(installed.read_bytes()).hexdigest(),
                    seed_sha256=hashlib.sha256(json.dumps(actual).encode()).hexdigest(),
                    prompt_sha256=hashlib.sha256(prompt.encode()).hexdigest())

    return isolated_pair(binary, skill, arm, prepare, observe)[1]


if __name__ == "__main__":
    try:
        binary, skill, arm = sys.argv[1:]
        seen = set()
        for line in sys.stdin:
            row = json.loads(line)
            if row["id"] in seen:
                raise ValueError("Duplicate step")
            seen.add(row["id"])
            print(json.dumps(run_step(Path(binary), Path(skill), arm, row)), flush=True)
        if not seen:
            raise ValueError("Empty input")
    except (OSError, ValueError, KeyError, TypeError, AttributeError, IndexError, sqlite3.Error,
            subprocess.SubprocessError):
        print(json.dumps(dict(error="invalid_offline_probe")))
        sys.exit(1)
