import hashlib
import json
from pathlib import Path
import sys
from uuid import UUID

sys.path.insert(0, str(Path(__file__).resolve().parent))
from baseline import ARTIFACTS, pinned, prompts


FIXTURE_HASH = "beaef1d41b0b60cbc9137f1f8647f2ffd31513bd06f14c711c0a93658be662de"


def plan() -> list:
    data = Path(__file__).with_name("scenarios.json").read_bytes()
    if hashlib.sha256(data).hexdigest() != FIXTURE_HASH:
        raise ValueError("Scenario drift")
    scenarios = json.loads(data)
    original = prompts()
    prefix = json.loads(pinned("smoke", Path(__file__).with_name("smoke.json").read_bytes()))["prefix"]
    steps = []
    for identity, role, source, fixtures, text in scenarios["steps"]:
        prompt = original[identity] if text is None else prefix + text
        seed = []
        for fixture in fixtures:
            if fixture == "fill25":
                seed.extend([[f"Independent fixture {index}", "", "", ""] for index in range(25)])
            else:
                seed.append(scenarios["fixtures"][fixture])
        steps.append(dict(id=identity, role=role, source=source, prompt=prompt, seed=seed, size=len(seed),
                          seed_sha256=hashlib.sha256(json.dumps(seed).encode()).hexdigest(),
                          prompt_sha256=hashlib.sha256(prompt.encode()).hexdigest()))
    return steps


def verify_probes(rows, arm: str) -> dict:
    if arm not in {"w0", "w1", "g1"}:
        raise ValueError("Invalid arm")
    binary = ARTIFACTS["g1_binary" if arm == "g1" else "binary"]
    threads = set()
    for step, row in zip(plan(), rows, strict=True):
        expected = dict(id=step["id"], arm=arm, prompt_sha256=step["prompt_sha256"], size=step["size"],
                        seed_sha256=step["seed_sha256"], binary_sha256=binary, skill_sha256=ARTIFACTS[arm],
                        actions=[], changes=[], reads={}, request_output_cap=None,
                        error="provider_rejected", agent_exit=1, startup_in_request=True,
                        database_changed=False, usage_present=False, requests=1, upstream_requests=0, scored_turns=0)
        if any(key not in row or type(row[key]) is not type(value) or row[key] != value
               for key, value in expected.items()):
            raise ValueError("Unexpected probe")
        size = row.get("body_bytes")
        observed = row.get("observed")
        if type(size) is not int or not 0 < size < 900000 or not isinstance(observed, dict):
            raise ValueError("Missing request evidence")
        markers = {f"{index}.{field}" for index, memory in enumerate(step["seed"])
                   for field, value in zip(("title", "summary", "body", "quote"), memory, strict=True)
                   if value and value not in step["prompt"]}
        if observed.keys() != markers or any(observed[key] is not key.endswith(".title") for key in markers):
            raise ValueError("Unexpected fixture visibility")
        thread = UUID(row["thread_id"])
        events = row["events"]
        if (thread in threads or len(events) < 4 or events[0] != "thread.started"
                or any(kind != "item.completed" for kind in events[1:-3])
                or events[-3:] != ["turn.started", "error", "turn.failed"]):
            raise ValueError("Invalid turn")
        threads.add(thread)
    return dict(arm=arm, mode="fixture_rejection", scenarios_sha256=FIXTURE_HASH, requests=len(threads),
                binary_sha256=binary, skill_sha256=ARTIFACTS[arm],
                upstream_requests=0, scored_turns=0, live_gate="not_run")


if __name__ == "__main__":
    try:
        if sys.argv[1:] == ["--probe-inputs"]:
            for step in plan():
                print(json.dumps({key: step[key] for key in ("id", "prompt", "seed")}))
            sys.exit(0)
        mode, arm = sys.argv[1:]
        if mode != "--verify-probes":
            raise ValueError("Invalid mode")
        print(json.dumps(verify_probes(map(json.loads, sys.stdin), arm)))
    except (OSError, ValueError, KeyError, TypeError, AttributeError, IndexError):
        print(json.dumps(dict(error="invalid_scenario_run")))
        sys.exit(1)
