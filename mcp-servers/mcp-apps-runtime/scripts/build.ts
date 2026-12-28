// dist/server.js, and what every app's screen starts with: dist/bridge.js and dist/base.css.
import fs from "node:fs/promises";
import path from "node:path";

const root = path.join(import.meta.dirname, "..");
const dist = path.join(root, "dist");
await fs.rm(dist, { recursive: true, force: true });

async function bundle(options: Bun.BuildConfig) {
  const built = await Bun.build({ outdir: dist, ...options });
  if (!built.success) throw new AggregateError(built.logs, "build failed");
}
await bundle({ entrypoints: [path.join(root, "server/main.ts")], target: "bun", naming: "server.js" });
await bundle({ entrypoints: [path.join(root, "browser/bridge.ts")], target: "browser", format: "iife", minify: true, naming: "bridge.js" });

// The kit's theme is a Tailwind entry; a screen needs only its variables.
const theme = await fs.readFile(path.join(root, "../mcp-apps-kit/theme.css"), "utf8");
const variables = /^:root \{[\s\S]*?^\}/m.exec(theme)?.[0];
if (!variables) throw new Error("mcp-apps-kit/theme.css has no :root block");
await Bun.write(path.join(dist, "base.css"), `${variables}\n${await fs.readFile(path.join(root, "browser/base.css"), "utf8")}`);
