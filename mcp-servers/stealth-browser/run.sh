#!/bin/sh
# The browser leaves through HTTPS_PROXY when it is set: on the platform the
# manager injects the instance's egress exit there
# (http://mcp:<token>@egress-exit-proxy:3128); on a workspace's own machine the
# connection may set its own proxy there. Firefox does not read proxy
# variables, so the route reaches the browser through a settings file. Without
# a proxy the browser leaves from the host's address (settings.direct.json).
set -eu

dir=/opt/stealth-browser
if [ -n "${HTTPS_PROXY:-}" ]; then
  case "$HTTPS_PROXY" in
    *://*) scheme="${HTTPS_PROXY%%://*}"; route="${HTTPS_PROXY#*://}" ;;
    *) scheme=http; route="$HTTPS_PROXY" ;;
  esac
  route="${route%/}"
  case "$route" in
    *@*:*)
      credentials="${route%@*}"
      export PROXY_SERVER="${scheme}://${route##*@}"
      export PROXY_USERNAME="${credentials%%:*}"
      case "$credentials" in
        *:*) export PROXY_PASSWORD="${credentials#*:}" ;;
        *) export PROXY_PASSWORD="" ;;
      esac
      export CAMOUFOX_MCP_CONFIG="$dir/settings.json"
      ;;
    *@*) echo "stealth-browser: HTTPS_PROXY has no port" >&2; exit 1 ;;
    *:*)
      export PROXY_SERVER="${scheme}://${route}"
      export CAMOUFOX_MCP_CONFIG="$dir/settings.noauth.json"
      ;;
    *) echo "stealth-browser: HTTPS_PROXY is not [scheme://][user:password@]host:port" >&2; exit 1 ;;
  esac
else
  export CAMOUFOX_MCP_CONFIG="$dir/settings.direct.json"
fi

# Firefox needs a writable home; /tmp is the pod's scratch, replaced at start.
# The baked browser is linked in where camoufox-js looks ($HOME/.cache/camoufox).
export HOME=/tmp/home
mkdir -p "$HOME/.cache"
ln -sfn /opt/browser-home/.cache/camoufox "$HOME/.cache/camoufox"
# gVisor cannot host Firefox's process sandboxes (no user namespaces).
export MOZ_DISABLE_CONTENT_SANDBOX=1 MOZ_DISABLE_GMP_SANDBOX=1 MOZ_DISABLE_RDD_SANDBOX=1 \
  MOZ_DISABLE_SOCKET_PROCESS_SANDBOX=1 MOZ_DISABLE_UTILITY_SANDBOX=1

exec /opt/mcp-base/venv/bin/python -m mcp_base node "$dir/start.mjs" "$dir/node_modules/camoufox-mcp/dist"
