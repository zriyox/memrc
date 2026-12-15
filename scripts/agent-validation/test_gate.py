import http.client
import json
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

from gate import Batch, gate

MODEL = "model-x"


def stream(kind="response.completed", inputs=40, cached=30, output=7, reasoning=3, usage=True):
    final = {"type": kind, "response": {"usage": {
        "input_tokens": inputs, "input_tokens_details": {"cached_tokens": cached},
        "output_tokens": output, "output_tokens_details": {"reasoning_tokens": reasoning}}}}
    lines = ['data: {"type":"response.output_text.delta","delta":"hi"}', ""]
    if usage:
        lines += ["data: " + json.dumps(final), ""]
    return "\n".join(lines).encode()


class Provider(BaseHTTPRequestHandler):
    """Stands in for the paid provider, the one thing these tests may not call."""

    def log_message(self, *args):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.server.seen.append((body, self.headers.get("Authorization")))
        reply = self.server.replies.pop(0)
        self.send_response(reply[0])
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(reply[1])


class GateTest(unittest.TestCase):
    def setUp(self):
        self.folder = tempfile.TemporaryDirectory()
        self.addCleanup(self.folder.cleanup)
        self.ledger = Path(self.folder.name) / "ledger.jsonl"
        self.provider = HTTPServer(("127.0.0.1", 0), Provider)
        self.provider.seen, self.provider.replies = [], []
        self.serve(self.provider)

    def serve(self, server):
        worker = threading.Thread(target=server.serve_forever, args=(0.02,))
        worker.start()
        self.addCleanup(lambda: (server.shutdown(), worker.join(), server.server_close()))

    def open(self, tokens=100000, requests=5, output_limit=50, body_limit=900000):
        port = self.provider.server_port
        self.batch = Batch(self.ledger, tokens=tokens, requests=requests)
        server = gate(self.batch, MODEL, output_limit, lambda: http.client.HTTPConnection("127.0.0.1", port, timeout=5),
                      lambda: {"Authorization": "Bearer secret", "Content-Type": "application/json"}, body_limit)
        self.serve(server)
        self.port = server.server_port

    def post(self, payload=None, path="/v1/responses"):
        payload = dict(model=MODEL, stream=True, input="hello") if payload is None else payload
        client = http.client.HTTPConnection("127.0.0.1", self.port, timeout=5)
        self.addCleanup(client.close)
        client.request("POST", path, body=json.dumps(payload))
        response = client.getresponse()
        return response.status, response.read()

    def records(self):
        return [json.loads(line) for line in self.ledger.read_text().splitlines()]

    def test_caps_the_output_and_charges_what_the_provider_reports(self):
        self.open()
        for kind in ("response.completed", "response.incomplete"):
            self.provider.replies.append((200, stream(kind)))
        self.assertEqual(self.post(dict(model=MODEL, stream=True, input="a", max_output_tokens=99999)),
                         (200, stream()))
        self.assertEqual(self.post()[0], 200)
        sent = self.provider.seen
        self.assertEqual([body["max_output_tokens"] for body, key in sent], [50, 50])
        self.assertEqual(sent[0][1], "Bearer secret")
        self.assertEqual(self.batch.total, dict(input_tokens=80, cached_input_tokens=60, cache_write_input_tokens=0,
                                                output_tokens=14, reasoning_output_tokens=6))
        self.assertEqual([row.get("charged") for row in self.records()], [None, 47, None, 47])

    def test_stops_before_the_budget_or_request_count_is_passed(self):
        self.open(tokens=150, requests=5)
        self.provider.replies.append((200, stream()))
        self.assertEqual(self.post()[0], 200)
        self.assertEqual(self.post()[0], 403)  # 103 left, and one more could cost its body plus 50
        self.assertEqual(len(self.provider.seen), 1)
        self.assertEqual(self.records()[-1]["stopped"], "budget")

    def test_request_count_is_a_limit_too(self):
        self.open(requests=1)
        self.provider.replies.append((200, stream()))
        self.assertEqual([self.post()[0], self.post()[0]], [200, 403])
        self.assertEqual(len(self.provider.seen), 1)

    def test_anything_unaccounted_for_stops_the_batch(self):
        for name, reply in (("over the output cap", (200, stream(output=51))),
                            ("over the reserved input", (200, stream(inputs=10 ** 6, cached=0))),
                            ("no usage in the stream", (200, stream(usage=False))),
                            ("provider error", (500, b"no"))):
            with self.subTest(name):
                self.ledger.unlink(missing_ok=True)
                self.provider.seen.clear()
                self.open()
                self.provider.replies[:] = [reply, (200, stream())]
                first = self.post()[0]
                self.assertEqual(first, 502 if reply[0] == 500 else 200)
                self.assertEqual(self.post()[0], 403)
                self.assertEqual(len(self.provider.seen), 1)
                self.assertEqual(sum(self.batch.total.values()), 0)

    def test_refuses_what_it_was_not_opened_for(self):
        self.open(body_limit=200)
        for payload, path, status in ((dict(model="other", stream=True), "/v1/responses", 400),
                                      (dict(model=MODEL, stream=False), "/v1/responses", 400),
                                      (dict(model=MODEL, stream=True), "/v1/chat/completions", 403),
                                      (dict(model=MODEL, stream=True, input="x" * 300), "/v1/responses", 403),
                                      ([1], "/v1/responses", 400)):
            self.assertEqual(self.post(payload, path)[0], status)
        self.assertEqual(self.provider.seen, [])
        self.assertEqual(self.ledger.read_text(), "")


if __name__ == "__main__":
    unittest.main()
