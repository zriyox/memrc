import json
import os
from pathlib import Path
import sys
import tempfile
from threading import Lock

sys.path.insert(0, str(Path(__file__).resolve().parent))
from events import check_usage


COUNTS = ("input_tokens", "cached_input_tokens", "cache_write_input_tokens",
          "output_tokens", "reasoning_output_tokens")


def positive(value):
    return type(value) is int and value > 0


class Batch:
    def __init__(self, ledger: Path, *, tokens: int, requests: int):
        if not positive(tokens) or not positive(requests):
            raise ValueError("missing limits")
        self.lock = Lock()
        self.tokens = tokens
        self.requests = requests
        self.count = 0
        self.pending = None
        self.closed = False
        self.total = dict.fromkeys(COUNTS, 0)
        self.turn = dict.fromkeys(COUNTS, 0)
        self.ledger = ledger
        with os.fdopen(os.open(ledger, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as file:
            self.identity = os.fstat(file.fileno())

    def record(self, **fields):
        descriptor = os.open(self.ledger, os.O_APPEND | os.O_WRONLY | os.O_NOFOLLOW)
        with os.fdopen(descriptor, "a") as file:
            current = os.fstat(descriptor)
            if (not os.path.samestat(self.identity, current) or current.st_size != self.identity.st_size
                    or current.st_nlink != 1 or current.st_mode & 0o077):
                raise ValueError("ledger changed")
            print(json.dumps(dict(sequence=self.count, **fields)), file=file)
            file.flush()
            os.fsync(descriptor)
            self.identity = os.fstat(descriptor)

    def reserve(self, input_limit: int, output_limit: int):
        with self.lock:
            if self.closed or self.pending:
                raise ValueError("batch stopped or charge pending")
            self.closed = True
            if not positive(input_limit) or not positive(output_limit):
                self.record(stopped="missing limits")
                raise ValueError("missing request limits")
            remaining = self.tokens - self.total["input_tokens"] - self.total["output_tokens"]
            if self.count >= self.requests or input_limit + output_limit > remaining:
                self.record(stopped="budget")
                raise ValueError("budget exhausted")
            self.pending = input_limit, output_limit
            self.count += 1
            self.record(reserved=input_limit + output_limit, input_limit=input_limit,
                        output_limit=output_limit, token_cap=self.tokens, request_cap=self.requests)
            self.closed = False

    def settle(self, usage: dict):
        with self.lock:
            if self.closed or not self.pending:
                raise ValueError("no open reservation")
            self.closed = True
            try:
                charged = check_usage(usage)
            except (KeyError, TypeError, ValueError) as error:
                self.record(stopped="invalid usage")
                raise ValueError("invalid usage") from error
            counts = {key: usage[key] for key in COUNTS}
            if counts["input_tokens"] > self.pending[0] or counts["output_tokens"] > self.pending[1]:
                self.record(stopped="reservation exceeded", actual=counts)
                raise ValueError("reservation exceeded")
            self.record(charged=charged, usage=counts)
            for key, value in counts.items():
                self.total[key] += value
                self.turn[key] += value
            self.pending = None
            self.closed = False

    def finish(self, agent_usage: dict, *, final=True) -> dict:
        with self.lock:
            if self.closed or self.pending:
                raise ValueError("batch stopped or charge pending")
            self.closed = True
            try:
                check_usage(agent_usage)
            except (KeyError, TypeError, ValueError) as error:
                self.record(stopped="invalid turn")
                raise ValueError("invalid turn") from error
            if any(agent_usage[key] != self.turn[key] for key in COUNTS):
                self.record(stopped="usage mismatch")
                raise ValueError("usage mismatch")
            report = dict(tokens=check_usage(self.total), requests=self.count, usage=self.total.copy())
            self.record(reconciled=self.turn, final=final)
            self.turn = dict.fromkeys(COUNTS, 0)
            self.closed = final
            return report


def replay(payload: dict) -> dict:
    with tempfile.TemporaryDirectory(prefix="memrc-accept.", dir=Path("/tmp").resolve()) as folder:
        batch = Batch(Path(folder) / "usage.jsonl", tokens=payload["tokens"], requests=payload["requests"])
        for entry in payload["entries"]:
            batch.reserve(entry["input_limit"], entry["output_limit"])
            batch.settle(entry["usage"])
        return batch.finish(payload["agent_usage"])


if __name__ == "__main__":
    try:
        print(json.dumps(dict(mode="offline", upstream_requests=0, **replay(json.load(sys.stdin)))))
    except (OSError, ValueError, KeyError, TypeError):
        print(json.dumps(dict(mode="offline", upstream_requests=0, error="unverified_budget")))
        sys.exit(1)
