import json
import sys
from uuid import UUID


NOTICES = {
    "`--dangerously-bypass-hook-trust` is enabled. Enabled hooks may run without review for this invocation.",
    "Model metadata for `gpt-6.2-sol` not found. Defaulting to fallback metadata; "
    "this can degrade performance and cause issues.",
}


def check_usage(usage: dict) -> int:
    for key in ("input_tokens", "cached_input_tokens", "cache_write_input_tokens",
                "output_tokens", "reasoning_output_tokens"):
        if type(usage[key]) is not int or usage[key] < 0:
            raise ValueError("Invalid token count")
    if (not usage["input_tokens"] or not usage["output_tokens"]
            or usage["cached_input_tokens"] > usage["input_tokens"]
            or usage["cache_write_input_tokens"] > usage["input_tokens"]
            or usage["reasoning_output_tokens"] > usage["output_tokens"]):
        raise ValueError("Inconsistent usage")
    return usage["input_tokens"] + usage["output_tokens"]


def audit(stream, exit_code: int) -> dict:
    if exit_code != 0:
        raise ValueError("Agent failed")
    events = [json.loads(line) for line in stream]
    if len(events) < 4 or events[0]["type"] != "thread.started" or events[-1]["type"] != "turn.completed":
        raise ValueError("Incomplete turn")
    thread = str(UUID(events[0]["thread_id"]))
    started = False
    pending, finished = {}, set()
    commands, notices = [], []
    answer = ""
    for event in events[1:-1]:
        action = event["type"]
        if action == "turn.started" and not started:
            started = True
            continue
        if action not in ("item.started", "item.completed"):
            raise ValueError("Unexpected event")
        item = event["item"]
        kind, identity = item["type"], item["id"]
        if not isinstance(identity, str) or not identity or identity in finished:
            raise ValueError("Invalid item ID")
        if kind == "error" and action == "item.completed" and item["message"] in NOTICES:
            notices.append(item["message"])
        elif not started:
            raise ValueError("Item outside turn")
        elif kind == "command_execution":
            command = item["command"]
            if not isinstance(command, str) or not command.strip():
                raise ValueError("Empty command")
            if action == "item.started" and identity not in pending and item["status"] == "in_progress":
                pending[identity] = command
                continue
            if (action != "item.completed" or pending.pop(identity) != command
                    or item["status"] != "completed" or type(item["exit_code"]) is not int
                    or item["exit_code"] != 0 or not isinstance(item["aggregated_output"], str)):
                raise ValueError("Failed tool")
            commands.append(item)
            answer = ""
        elif kind == "agent_message" and action == "item.completed" and isinstance(item["text"], str):
            answer = item["text"].strip()
        else:
            raise ValueError("Unexpected item")
        finished.add(identity)
    if not started or pending or not answer:
        raise ValueError("Missing turn evidence")
    usage = events[-1]["usage"]
    return dict(thread_id=thread, commands=commands, notices=notices, answer=answer,
                usage=usage, total_tokens=check_usage(usage))


if __name__ == "__main__":
    try:
        code, = sys.argv[1:]
        print(json.dumps(audit(sys.stdin, int(code)), ensure_ascii=False))
    except (ValueError, KeyError, TypeError, AttributeError, IndexError):
        print(json.dumps({"error": "invalid_agent_turn"}))
        sys.exit(1)
