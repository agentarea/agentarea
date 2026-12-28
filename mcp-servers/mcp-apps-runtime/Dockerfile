# One image for every app built from code (docs/guides/mcp/build-an-app.md).
# The apps are not in it: an app's files and data live in its instance's MCP
# storage, so it needs MCP_MANAGER_URL, MCP_INSTANCE_ID and MCP_STORAGE_TOKEN.
#
# Build context is mcp-servers/: the server imports the shared kit from
# ../mcp-apps-kit.
FROM oven/bun:1.4.3-slim AS build

WORKDIR /src/mcp-apps-runtime
COPY mcp-apps-runtime/package.json mcp-apps-runtime/bun.lock ./
RUN bun install --frozen-lockfile
COPY mcp-apps-kit/ /src/mcp-apps-kit/
COPY mcp-apps-runtime/ ./
RUN bun run build

FROM oven/bun:1.4.3-slim

WORKDIR /app
COPY --from=build /src/mcp-apps-runtime/dist/ dist/

# AgentArea runs docker-type MCP connections on container port 8000.
ENV MCP_HOST=0.0.0.0 \
    MCP_PORT=8000

EXPOSE 8000
USER bun
CMD ["bun", "dist/server.js"]
