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


def view(action: dict, session: str, request_id: int) -> dict:
    """What a person beside the task sees after an action of theirs."""
    result, _ = rpc({"jsonrpc": "2.0", "id": request_id, "method": "tools/call",
                     "params": {"name": "browser_view", "arguments": {"action": action}}}, session)
    content = result.get("content", [])
    if result.get("isError") or [c["type"] for c in content] != ["image", "text"]:
        sys.exit(f"browser_view showed no page: {str(content)[:500]}")
    if not base64.b64decode(content[0]["data"]).startswith(b"\xff\xd8"):
        sys.exit("browser_view's picture is not a JPEG")
    state = json.loads(content[1]["text"])
    if state.get("error"):
        sys.exit(f"browser_view {action}: {state['error']}")
    return state


def call(name: str, arguments: dict, session: str, request_id: int) -> str:
    result, _ = rpc({"jsonrpc": "2.0", "id": request_id, "method": "tools/call",
                     "params": {"name": name, "arguments": arguments}}, session)
    text = "".join(c.get("text", "") for c in result.get("content", []))
    if result.get("isError"):
        sys.exit(f"{name} returned an error: {text[:2000]}")
    return text


def refused(name: str, arguments: dict, session: str, request_id: int) -> None:
    """The agent gets an error, and nothing of the container's files."""
    result, _ = rpc({"jsonrpc": "2.0", "id": request_id, "method": "tools/call",
                     "params": {"name": name, "arguments": arguments}}, session)
    if not result.get("isError"):
        sys.exit(f"{name} {arguments} was let through: {str(result)[:500]}")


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
# A person's link starts the browser when the agent has not.
state = view({"type": "new", "url": "https://example.com/"}, session, 2)
if len(state["pages"]) != 1:
    sys.exit(f"the link did not open in one page: {state}")
text = call("get_page_text", {}, session, 3)

if "Example Domain" not in text:
    sys.exit(f"page text did not arrive: {text[:500]!r}")
# A person's clicks and keys reach the page: they fill a field of a page of ours.
call("navigate_page", {"url": "data:text/html,<title>t</title><input style='position:fixed;left:0;top:0;width:300px;height:60px'"
                              " oninput='document.title=this.value'>"}, session, 4)
view({"type": "click", "x": 100, "y": 30}, session, 5)
view({"type": "text", "text": "hello"}, session, 6)
state = view({"type": "key", "key": "Backspace"}, session, 7)
if [p["title"] for p in state["pages"]] != ["hell"]:
    sys.exit(f"the click and keys did not reach the page: {state}")
if view({"type": "keep"}, session, 8).get("kept") is not True:
    sys.exit("the session was not written when asked")
# The kept logins are in the container; the agent reads no file of it.
KEPT = "file:///state/launch.json"
refused("navigate_page", {"url": KEPT}, session, 9)
refused("new_page", {"url": KEPT}, session, 10)
refused("save_session", {"sessionId": "any", "outputPath": "/tmp/session.json"}, session, 11)
refused("create_session", {"contextPath": "/state/launch.json"}, session, 12)
READ = f"(async () => {{ try {{ return await (await fetch('{KEPT}')).text(); }} catch (e) {{ return 'blocked'; }} }})()"
for request_id, url in ((13, "about:blank"), (15, "data:text/html,<iframe src='file:///state/launch.json'></iframe>")):
    call("new_page", {"url": url}, session, request_id)
    read = call("evaluate_isolated", {"script": READ}, session, request_id + 1)
    if "cookies" in read:
        sys.exit(f"a script on {url} read the kept logins")
if not PROXIED:
    print("ok: page loaded without a proxy")
    sys.exit(0)
if not any(target.startswith("example.com:") and auth == EXPECTED_AUTH for target, auth in seen):
    sys.exit(f"the browser did not leave through the proxy with its credentials: {seen}")
print(f"ok: page loaded through the proxy ({len(seen)} CONNECTs)")
