"""Smoke test for the stealth-browser image.

With a proxy: starts a CONNECT proxy on 127.0.0.1 that demands the credentials
the container was given (or none, for a proxy without a login), then asks the running image (over its MCP endpoint)
to open a page. Passes when the page text arrives and the proxy saw the
browser's CONNECT with those credentials, i.e. the route reached Firefox,
which ignores proxy env.

Without one: the container was started with no HTTPS_PROXY (a workspace's own
machine); passes when the page text arrives.

    python3 smoke.py <mcp-url> [<proxy-port> [<user> <token>]]
"""

import base64
import json
import select
import socket
import sys
import threading
import urllib.request

if len(sys.argv) not in (2, 3, 5):
    sys.exit("usage: smoke.py <mcp-url> [<proxy-port> [<user> <token>]]")
MCP_URL = sys.argv[1]
PROXIED = len(sys.argv) > 2
if PROXIED:
    PROXY_PORT = int(sys.argv[2])
    EXPECTED_AUTH = ""
    if len(sys.argv) == 5:
        EXPECTED_AUTH = "Basic " + base64.b64encode(f"{sys.argv[3]}:{sys.argv[4]}".encode()).decode()
seen: list[tuple[str, str]] = []


def handle(client: socket.socket) -> None:
    with client:
        head = b""
        while b"\r\n\r\n" not in head:
            chunk = client.recv(4096)
            if not chunk:
                return
            head += chunk
        lines = head.split(b"\r\n\r\n")[0].decode(errors="replace").split("\r\n")
        method, target = lines[0].split(" ")[:2]
        auth = next((l.split(":", 1)[1].strip() for l in lines[1:] if l.lower().startswith("proxy-authorization:")), "")
        seen.append((target, auth))
        if method != "CONNECT" or auth != EXPECTED_AUTH:
            client.sendall(b"HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic\r\n\r\n")
            return
        host, port = target.rsplit(":", 1)
        with socket.create_connection((host, int(port)), timeout=30) as upstream:
            client.sendall(b"HTTP/1.1 200 Connection established\r\n\r\n")
            pair = [client, upstream]
            while True:
                readable, _, _ = select.select(pair, [], [], 60)
                if not readable:
                    return
                for s in readable:
                    data = s.recv(65536)
                    if not data:
                        return
                    (upstream if s is client else client).sendall(data)


def serve(listener: socket.socket) -> None:
    while True:
        conn, _ = listener.accept()
        threading.Thread(target=handle, args=(conn,), daemon=True).start()


def rpc(payload: dict, session: str | None, timeout: float = 180) -> tuple[dict | None, str | None]:
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
               "MCP-Protocol-Version": "2025-06-18"}
    if session:
        headers["Mcp-Session-Id"] = session
    request = urllib.request.Request(MCP_URL, json.dumps(payload).encode(), headers)
    with urllib.request.urlopen(request, timeout=timeout) as response:
        session = response.headers.get("Mcp-Session-Id") or session
        body = response.read().decode()
    if "id" not in payload or not body.strip():
        return None, session
    if response.headers.get("Content-Type", "").startswith("text/event-stream"):
        events = [json.loads(l[5:]) for l in body.splitlines() if l.startswith("data:") and l[5:].strip()]
        message = next(e for e in events if e.get("id") == payload["id"])
    else:
        message = json.loads(body)
    if "error" in message:
        sys.exit(f"{payload['method']} failed: {message['error']}")
    return message["result"], session


def call(name: str, arguments: dict, session: str, request_id: int) -> str:
    result, _ = rpc({"jsonrpc": "2.0", "id": request_id, "method": "tools/call",
                     "params": {"name": name, "arguments": arguments}}, session)
    text = "".join(c.get("text", "") for c in result.get("content", []))
    if result.get("isError"):
        sys.exit(f"{name} returned an error: {text[:2000]}")
    return text


if PROXIED:
    listener = socket.socket()
    listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    listener.bind(("127.0.0.1", PROXY_PORT))
    listener.listen(64)
    threading.Thread(target=serve, args=(listener,), daemon=True).start()

_, session = rpc({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
    "protocolVersion": "2025-06-18", "capabilities": {},
    "clientInfo": {"name": "stealth-browser-smoke", "version": "1"}}}, None)
rpc({"jsonrpc": "2.0", "method": "notifications/initialized"}, session)
call("new_page", {"url": "https://example.com/"}, session, 2)
text = call("get_page_text", {}, session, 3)

if "Example Domain" not in text:
    sys.exit(f"page text did not arrive: {text[:500]!r}")
if not PROXIED:
    print("ok: page loaded without a proxy")
    sys.exit(0)
if not any(target.startswith("example.com:") and auth == EXPECTED_AUTH for target, auth in seen):
    sys.exit(f"the browser did not leave through the proxy with its credentials: {seen}")
print(f"ok: page loaded through the proxy ({len(seen)} CONNECTs)")
