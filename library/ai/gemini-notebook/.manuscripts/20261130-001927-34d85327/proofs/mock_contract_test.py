import base64
import json
import os
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlsplit

binary = Path(sys.argv[1]).resolve()
media = b"%PDF-1.4\nPrinting Press test fixture\n"
notebook = {"name": "notebooks/research", "displayName": "Weekly research"}
second = {"name": "notebooks/shared", "displayName": "Shared references"}
reference_url = "https://ai.google.dev/gemini-api/docs"
source = {
    "name": "notebooks/research/sources/reference",
    "displayName": "Gemini API reference",
    "originalUrl": reference_url,
    "state": "ACTIVE",
}
duplicate = {**source, "name": "notebooks/research/sources/reference-copy", "state": "FAILED",
             "error": {"code": 3, "message": "Mock extraction failure"}}
created = {"name": "notebooks/research/sources/generated", "state": "PROCESSING"}
requests = []
errors = []
source_checks = 0


class MockNotebookAPI(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def reply(self, result=None, code=200, headers=None):
        data = b"" if result is None else json.dumps(result).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", len(data))
        for key, value in (headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(data)

    def handle_request(self):
        global source_checks
        target = urlsplit(self.path)
        path, query = target.path, parse_qs(target.query)
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        requests.append((self.command, path, query))
        try:
            if path == "/upload/session":
                assert self.headers.get("Authorization") is None
                assert self.headers.get("X-Goog-User-Project") is None
                assert self.headers.get("X-Goog-Upload-Command") == "upload, finalize"
                assert self.headers.get("X-Goog-Upload-Offset") == "0"
                assert raw == media
                return self.reply({"source": created})
            assert self.headers.get("Authorization") == "Bearer local-notebook-test-value"
            assert self.headers.get("X-Goog-User-Project") == "notebook-fixture-project"
            if self.command == "GET" and path == "/v1/notebooks":
                if "pageToken" not in query:
                    return self.reply({"notebooks": [notebook], "nextPageToken": "notebook-next"})
                assert query["pageToken"] == ["notebook-next"]
                return self.reply({"notebooks": [second]})
            if self.command == "GET" and path == "/v1/notebooks/research":
                return self.reply(notebook)
            if self.command == "GET" and path == "/v1/notebooks/shared/sources":
                return self.reply({})
            if self.command == "GET" and path == "/v1/notebooks/research/sources":
                if "pageToken" not in query:
                    return self.reply({"sources": [source], "nextPageToken": "source-next"})
                assert query["pageToken"] == ["source-next"]
                return self.reply({"sources": [duplicate]})
            if self.command == "GET" and path == "/v1/notebooks/research/sources/reference":
                source_checks += 1
                state = "PROCESSING" if source_checks == 2 else "ACTIVE"
                return self.reply({**source, "state": state})
            if self.command == "POST" and path == "/v1/notebooks":
                assert json.loads(raw) == {"displayName": "Weekly research"}
                return self.reply(notebook)
            if self.command == "PATCH" and path == "/v1/notebooks/research":
                assert query["updateMask"] == ["displayName"]
                assert json.loads(raw) == {"displayName": "Updated research"}
                return self.reply({**notebook, "displayName": "Updated research"})
            if self.command == "POST" and path == "/v1/notebooks/research/sources":
                body = json.loads(raw)
                if "webContent" in body:
                    assert body["webContent"] == {"url": reference_url}
                else:
                    assert body["textContent"] == {"content": "# Architecture"}
                    assert body["mimeType"] == "text/markdown"
                return self.reply(created)
            if self.command == "POST" and path == "/upload/v1/notebooks/research/sources:upload":
                if self.headers.get("X-Goog-Upload-Protocol") == "resumable":
                    assert self.headers.get("X-Goog-Upload-Command") == "start"
                    assert self.headers.get("X-Goog-Upload-Header-Content-Length") == str(len(media))
                    assert self.headers.get("X-Goog-Upload-Header-Content-Type") == "application/pdf"
                    assert json.loads(raw) == {"source": {"displayName": "Reference PDF"}}
                    return self.reply(headers={"X-Goog-Upload-URL": base_url + "/upload/session?upload_id=local-only"})
                if query.get("source.displayName") == ["Retry boundary"]:
                    assert query["uploadType"] == ["media"]
                    assert self.headers.get("Content-Type") == "application/pdf"
                    assert raw == media
                    return self.reply({"error":{"code":503,"message":"Mock ambiguous outcome"}}, 503)
                assert query == {"uploadType": ["media"], "source.displayName": ["Reference PDF"]}
                assert self.headers.get("Content-Type") == "application/pdf"
                assert raw == media
                return self.reply({"source": created})
            if self.command == "GET" and path == "/v1/notebooks/missing":
                return self.reply({"error": {"code": 404, "status": "NOT_FOUND", "message": "Mock missing notebook"}}, 404)
            raise AssertionError(f"unexpected route {self.command} {path}")
        except Exception as exc:
            errors.append(repr(exc))
            return self.reply({"error": {"message": str(exc) or "mock contract assertion failed"}}, 500)

    do_GET = handle_request
    do_POST = handle_request
    do_PATCH = handle_request


with ThreadingHTTPServer(("127.0.0.1", 0), MockNotebookAPI) as server, tempfile.TemporaryDirectory(prefix="pp-notebook-mock-") as tmp:
    base_url = f"http://127.0.0.1:{server.server_port}"
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    env = {k: v for k, v in os.environ.items() if not k.startswith(("PRINTING_PRESS_VERIFY", "PRINTING_PRESS_DOGFOOD", "GEMINI_NOTEBOOK_"))}
    env.update(GEMINI_NOTEBOOK_HOME=tmp, GEMINI_NOTEBOOK_TOKEN="local-notebook-test-value", GEMINI_NOTEBOOK_BASE_URL=base_url,
               GEMINI_NOTEBOOK_QUOTA_PROJECT="notebook-fixture-project", GEMINI_NOTEBOOK_NO_LOCAL_DATA="1",
               GEMINI_NOTEBOOK_ALLOW_INSECURE_CREDENTIALS="1")

    def cli(*args, code=0, output_flag="--json"):
        completed = subprocess.run([str(binary), *args, output_flag],
                                   env=env, capture_output=True, text=True, timeout=12, check=False)
        assert completed.returncode == code, (args, completed.returncode, completed.stderr, completed.stdout)
        if completed.stdout:
            return json.loads(completed.stdout)
        return None

    def appears(output, field, value):
        if isinstance(output, dict):
            return output.get(field) == value or any(appears(v, field, value) for v in output.values())
        if isinstance(output, list):
            return any(appears(v, field, value) for v in output)
        return False

    output = cli("notebooks", "list", "--all", "--filter", "notebook.is_owner = true")
    assert appears(output, "name", second["name"])
    assert appears(output, "name", notebook["name"])
    assert requests[-1][2].get("filter") == ["notebook.is_owner = true"]
    assert appears(cli("notebooks", "get", "research"), "name", notebook["name"])
    assert appears(cli("notebooks", "create", "--display-name", "Weekly research"), "name", notebook["name"])
    changed = cli("notebooks", "patch", "research", "--display-name", "Updated research", "--update-mask", "displayName")
    assert appears(changed, "displayName", "Updated research")
    output = cli("sources", "list", "research", "--all")
    assert appears(output, "name", duplicate["name"])
    assert appears(cli("sources", "get", "research", "reference"), "state", "ACTIVE")
    assert appears(cli("sources", "create", "research", "--web-content-url", reference_url), "name", created["name"])
    assert appears(cli("sources", "create", "research", "--text-content-content", "# Architecture", "--mime-type", "text/markdown"), "name", created["name"])
    initial_request_count = len(requests)
    cli("sources", "create", "research", "--web-content-url", reference_url, "--text-content-content", "Invalid both", code=2)
    assert len(requests) == initial_request_count
    pdf = Path(tmp) / "reference.pdf"
    pdf.write_bytes(media)
    args = ("sources", "upload", "notebooks/research", "--file", str(pdf), "--display-name", "Reference PDF")
    preview = cli(*args, "--dry-run")
    assert preview["dry_run"] is True and preview["file"]["bytes"] == len(media)
    assert len(requests) == initial_request_count
    assert cli(*args)["source"]["name"] == created["name"]
    assert cli(*args, "--resumable")["source"]["name"] == created["name"]
    assert cli("sources", "inspect-file", "--file", str(pdf)) == {
        "filename": "reference.pdf", "mimeType": "application/pdf", "bytes": len(media)}
    assert cli("sources", "wait", "research", "reference", "--interval", "1s")["state"] == "ACTIVE"
    assert source_checks >= 3
    readiness = cli("sources", "readiness", "research")
    assert readiness["counts"]["ACTIVE"] == 1 and readiness["counts"]["FAILED"] == 1
    assert readiness["allReady"] is False
    agent_readiness = cli("sources", "readiness", "research", output_flag="--agent")
    assert appears(agent_readiness, "state", "FAILED") and appears(agent_readiness, "message", "Mock extraction failure")
    reconcile = cli("sources", "reconcile", "research", "--url", reference_url, "--url", "https://example.org/missing")
    assert len(reconcile["duplicates"]) == 1 and reconcile["missing"] == ["https://example.org/missing"]
    inventory = cli("notebooks", "inventory")
    assert inventory["complete"] is True and len(inventory["notebooks"]) == 2
    before = Path(tmp) / "before.json"
    after = Path(tmp) / "after.json"
    before.write_text(json.dumps(inventory))
    inventory["notebooks"][0]["sources"][0]["state"] = "FAILED"
    after.write_text(json.dumps(inventory))
    changes = cli("notebooks", "inventory-diff", "--before", str(before), "--after", str(after))
    assert changes["changeCount"] == 1
    assert changes["changes"][0]["before"]["state"] == "ACTIVE"
    assert changes["changes"][0]["after"]["state"] == "FAILED"
    before_extra = json.loads(before.read_text())
    for index in range(3):
        before_extra["notebooks"].append({"notebook":{"name":f"notebooks/removed-{index}"},"sources":[]})
        inventory["notebooks"].append({"notebook":{"name":f"notebooks/added-{index}"},"sources":[]})
    before.write_text(json.dumps(before_extra))
    after.write_text(json.dumps(inventory))
    agent_changes = cli("notebooks", "inventory-diff", "--before", str(before), "--after", str(after), output_flag="--agent")
    assert appears(agent_changes, "state", "FAILED") and appears(agent_changes, "state", "ACTIVE")
    cli("sources", "readiness", "research", "--max-pages-per-collection", "1", code=5)
    cli("notebooks", "get", "missing", code=3)
    before_mcp = len(requests)
    mcp = binary.with_name("gemini-notebook-pp-mcp")
    mcp_requests = [
        {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"local-test","version":"1"}}},
        {"jsonrpc":"2.0","method":"notifications/initialized"},
        {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{
            "name":"gemini-notebook_execute","arguments":{"endpoint_id":"sources.upload","confirm":True,"params":{
                "notebookId":"research","source.displayName":"Retry boundary",
                "content_type":"application/pdf","body_base64":base64.b64encode(media).decode(),
            }}}},
    ]
    result = subprocess.run([str(mcp)], env=env, capture_output=True, text=True, timeout=12, check=True,
                            input="".join(json.dumps(q)+"\n" for q in mcp_requests))
    responses = {item["id"]:item for item in map(json.loads, result.stdout.splitlines()) if "id" in item}
    assert responses[2]["result"]["isError"], responses[2]
    assert len(requests) == before_mcp + 1, requests[before_mcp:]
    assert not errors, errors
    server.shutdown()
    thread.join()
    print("PASS 8 REST methods, 2 upload transports, 5 workflows, bounded wait, request preview, validation, pagination, HTTP errors and no MCP upload replay.")
