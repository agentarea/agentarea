// Prints /in/main.ts as JavaScript, its types removed and its lines kept, or why it does
// not parse. It runs apart from the script, under the same limits.
import * as std from "qjs:std";
import "/in/sucrase.js";

const reply = (o) => { std.out.puts(JSON.stringify(o)); std.out.flush(); std.exit(0); };
const source = std.loadFile("/in/main.ts");
try { reply({ js: __strip(source) }); } catch (e) {
  const at = / \((\d+):\d+\)$/.exec(e.message);
  const line = at ? `(line ${at[1] - 1}: ${(source.split("\n")[at[1] - 1] || "").trim().slice(0, 200)})` : "";
  reply({ error: `${e.message.replace(/ \(\d+:\d+\)$/, "")} ${line}`.trim() });
}
