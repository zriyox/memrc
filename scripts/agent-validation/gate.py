"""Controller-side dispatch gate for paid trials.

Every model request from a trial goes through here. The gate forces an output
ceiling on the request, reserves the worst case in the ledger before sending,
and settles with the provider's own usage afterwards. Anything it cannot
account for stops the batch. It runs on the controller only: the key comes
from the environment, stays in this process and never reaches a trial host.
"""
import http.client
import json
import os
import sys
import urllib.parse
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from budget import Batch

FINAL = ("response.completed", "response.incomplete")


def usage_from(stream: bytes) -> dict:
    """Reads the provider's usage from the last event of a Responses stream."""
    found = None
    for line in stream.split(b"\n"):
        if not line.startswith(b"data:"):
            continue
        try:
            event = json.loads(line[5:])
        except ValueError:
            continue
        if isinstance(event, dict) and event.get("type") in FINAL:
            found = event["response"]["usage"]
    if found is None:
        raise ValueError("no usage")
    return dict(input_tokens=found["input_tokens"],
                cached_input_tokens=(found.get("input_tokens_details") or {}).get("cached_tokens", 0),
                cache_write_input_tokens=0,
                output_tokens=found["output_tokens"],
                reasoning_output_tokens=(found.get("output_tokens_details") or {}).get("reasoning_tokens", 0))


class Gate(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        server = self.server
        size = int(self.headers.get("Content-Length", "0"))
        if self.path != "/v1/responses" or not 0 < size <= server.body_limit:
            return self.send_error(403)
        try:
            request = json.loads(self.rfile.read(size))
        except ValueError:
            return self.send_error(400)
        if not isinstance(request, dict) or request.get("model") != server.model or request.get("stream") is not True:
            return self.send_error(400)
        request["max_output_tokens"] = server.output_limit
        body = json.dumps(request, ensure_ascii=False).encode()
        try:
            # A token is at least one byte, so the body size bounds the input.
            server.batch.reserve(len(body), server.output_limit)
        except ValueError:
            return self.send_error(403)
        try:
            server.batch.settle(usage_from(self.forward(body)))
        except (OSError, ValueError, KeyError, TypeError, http.client.HTTPException):
            pass  # the charge stays open, so the ledger refuses everything after it

    def forward(self, body: bytes) -> bytes:
        seen, alive = b"", True
        upstream = self.server.connect()
        try:
            upstream.request("POST", "/v1/responses", body=body, headers=self.server.headers())
            response = upstream.getresponse()
            if response.status != 200:
                response.read()
                self.send_error(502)
                raise ValueError("upstream status")
            self.send_response(200)
            self.send_header("Content-Type", response.getheader("Content-Type", "text/event-stream"))
            self.send_header("Connection", "close")
            self.end_headers()
            while chunk := response.read1(8192):
                seen += chunk
                if alive:
                    try:
                        self.wfile.write(chunk)
                        self.wfile.flush()
                    except (BrokenPipeError, ConnectionResetError):
                        alive = False  # keep reading: the usage is still owed
        finally:
            upstream.close()
        return seen


def gate(batch: Batch, model: str, output_limit: int, connect, headers, body_limit=900000) -> HTTPServer:
    server = HTTPServer(("127.0.0.1", 0), Gate)
    server.batch, server.model, server.output_limit = batch, model, output_limit
    server.connect, server.headers, server.body_limit = connect, headers, body_limit
    return server


def provider():
    """The real provider, from the environment `memrc secret run` fills in."""
    url = urllib.parse.urlsplit(os.environ.pop("API_URL").rstrip("/"))
    key = os.environ.pop("API_KEY")
    if url.scheme != "https" or url.path not in ("", "/v1") or not key:
        raise ValueError("provider")
    return (lambda: http.client.HTTPSConnection(url.hostname, timeout=120),
            lambda: {"Content-Type": "application/json", "Authorization": "Bearer " + key,
                     "Accept": "text/event-stream"})
