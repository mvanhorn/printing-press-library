import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

LOG = sys.argv[2]


class Handler(BaseHTTPRequestHandler):
    def respond(self):
        length = int(self.headers.get("Content-Length") or 0)
        if length:
            self.rfile.read(length)
        with open(LOG, "a") as handle:
            handle.write(f"{self.command} {self.path.split('?')[0]}\n")
        body = json.dumps(
            {
                "id": "00000000-0000-4000-8000-000000000001",
                "slug": "lasagne",
                "name": "lasagne",
                "items": [{"id": "00000000-0000-4000-8000-000000000001", "slug": "lasagne", "name": "lasagne"}],
                "imports": [],
                "total": 1,
                "page": 1,
                "total_pages": 1,
            }
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = respond

    def log_message(self, format, *args):
        pass


ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), Handler).serve_forever()
