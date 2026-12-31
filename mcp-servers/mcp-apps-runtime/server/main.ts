import { CallerContextError, callerFromHeaders, contextOptionsFromEnv, verifyContextToken } from "@kit/context/caller.ts";
import { openAppStore } from "@kit/store/store.ts";
import { createMcpExpressApp } from "@modelcontextprotocol/express";
import { toNodeHandler } from "@modelcontextprotocol/node";
import { createMcpHandler } from "@modelcontextprotocol/server";
import fs from "node:fs/promises";
import path from "node:path";
import { DB_FILE, MIGRATIONS } from "./db.ts";
import { createServer } from "./server.ts";

const port = Number.parseInt(process.env.MCP_PORT ?? "3431", 10);
// Loopback by default; a container sets 0.0.0.0.
const host = process.env.MCP_HOST ?? "127.0.0.1";

// Bundled, this file is dist/server.js; from source it is server/main.ts.
const dist = path.basename(import.meta.dirname) === "dist" ? import.meta.dirname : path.join(import.meta.dirname, "..", "dist");
const [css, bridge] = await Promise.all(["base.css", "bridge.js"].map((file) => fs.readFile(path.join(dist, file), "utf8")));
const head = `<style>${css}</style><script>${bridge!.replaceAll("</script", "<\\/script")}</script>`;

const contextOptions = contextOptionsFromEnv();
const store = await openAppStore({ file: DB_FILE, migrations: MIGRATIONS });

// The largest call is a file of save_file.
const app = createMcpExpressApp({ host, jsonLimit: "3mb" });
const mcp = toNodeHandler(
  createMcpHandler(
    async ({ requestInfo }) =>
      createServer(store, {
        caller: contextOptions && requestInfo ? await callerFromHeaders(requestInfo.headers, contextOptions) : null,
        callerRequired: contextOptions !== null,
        head,
      }),
    { legacy: "stateless", onerror: (error) => console.error("MCP request failed:", error) },
  ),
);
// A caller context that does not verify is refused before it reaches the MCP server.
if (contextOptions) {
  app.use("/mcp", async (req, res, next) => {
    const token = req.header("x-agentarea-context");
    if (token === undefined) return next();
    try {
      await verifyContextToken(token, contextOptions);
      next();
    } catch (error) {
      if (!(error instanceof CallerContextError)) return next(error);
      res.status(401).json({ jsonrpc: "2.0", id: req.body?.id ?? null, error: { code: -32001, message: error.message } });
    }
  });
}
app.all("/mcp", (req, res) => mcp(req, res, req.body));

app.listen(port, host, (error) => {
  if (error) {
    console.error("Failed to start MCP server:", error);
    process.exit(1);
  }
  console.log(`App runtime listening on http://${host}:${port}/mcp`);
  console.log(`App storage: ${store.file}, schema version ${store.schemaVersion}`);
});
