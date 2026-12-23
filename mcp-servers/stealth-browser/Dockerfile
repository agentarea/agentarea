# stealth-browser: camoufox-mcp (anti-detection Firefox) behind the mcp-base
# bridge, with the browser baked in: an exit-bound pod reaches nothing but its
# egress proxy, so nothing can be downloaded at start.
ARG MCP_BASE=agentarea/agentarea-mcp-base:0.1.2-e96f2e2
FROM ${MCP_BASE}

USER root
# Firefox's runtime libraries (headless still links GTK) and fonts pages render with.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libgtk-3-0t64 libdbus-glib-1-2 libasound2t64 libx11-xcb1 libxcomposite1 \
        libxdamage1 libxrandr2 libxtst6 libxcursor1 libxi6 libpci3 libgbm1 \
        fontconfig fonts-liberation fonts-noto-color-emoji ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/stealth-browser
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund && npm cache clean --force

RUN mkdir -p /opt/browser-home \
    && HOME=/opt/browser-home ./node_modules/.bin/camoufox-js fetch \
    && test -x /opt/browser-home/.cache/camoufox/camoufox-bin \
    && chown -R mcp /opt/browser-home

COPY settings.json settings.noauth.json settings.direct.json run.sh start.mjs view.mjs guard.mjs ./

# What the server keeps between runs (json_spec.state); a volume mounted here
# takes this directory's owner.
RUN mkdir /state && chown mcp /state

USER mcp
ENTRYPOINT ["/opt/stealth-browser/run.sh"]
