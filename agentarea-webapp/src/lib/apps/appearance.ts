import {
  MCP_UI_STYLE_TOKEN_NAMES,
  mcpUiStyleVariablesFromTokens,
} from "./styles";

/**
 * How the app looks now, as MCP Apps style variables. Read from the DOM:
 * next-themes puts the theme class on <html> in its own effect, which runs
 * after the effects of the components that ask.
 */
export function hostAppearance() {
  const root = document.documentElement;
  const computed = getComputedStyle(root);
  const tokens = Object.fromEntries(
    MCP_UI_STYLE_TOKEN_NAMES.map((name) => [
      name,
      computed.getPropertyValue(name),
    ])
  );
  return {
    theme: root.classList.contains("dark")
      ? ("dark" as const)
      : ("light" as const),
    variables: mcpUiStyleVariablesFromTokens(tokens),
  };
}

async function dataUrl(url: string): Promise<string> {
  const response = await fetch(url);
  if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
  const blob = await response.blob();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
}

function fontFaceRules(): CSSFontFaceRule[] {
  return [...document.styleSheets].flatMap((sheet) => {
    // A sheet of another origin (an extension's) does not show its rules.
    if (sheet.href && new URL(sheet.href).origin !== location.origin) return [];
    return [...sheet.cssRules].filter(
      (rule) => rule instanceof CSSFontFaceRule
    );
  });
}

async function readFont(): Promise<string> {
  const family = getComputedStyle(document.body).fontFamily;
  // The app loads a script of its font when it first shows one; a page may be
  // the first to.
  await document.fonts.load(`1em ${family}`, "Aя₽€");
  const name = (value: string) => value.replace(/["']/g, "").trim();
  const first = name(family.split(",")[0]);
  const ranges = new Set(
    [...document.fonts]
      .filter((face) => face.status === "loaded" && name(face.family) === first)
      .map((face) => face.unicodeRange)
  );
  // Several weights share one variable file: it goes in once.
  const files = new Map<string, { range: string; weights: number[] }>();
  for (const { style, parentStyleSheet } of fontFaceRules()) {
    const range = style.getPropertyValue("unicode-range");
    const source = /url\(["']?([^"')]+)/.exec(style.getPropertyValue("src"));
    if (
      !source ||
      name(style.getPropertyValue("font-family")) !== first ||
      !ranges.has(range)
    ) {
      continue;
    }
    const url = new URL(source[1], parentStyleSheet?.href ?? location.href);
    const file = files.get(url.href) ?? { range, weights: [] };
    file.weights.push(
      ...style.getPropertyValue("font-weight").split(" ").map(Number)
    );
    files.set(url.href, file);
  }
  const faces = await Promise.all(
    [...files].map(
      async ([url, { range, weights }]) =>
        `@font-face{font-family:"${first}";font-weight:${Math.min(...weights)} ${Math.max(...weights)};src:url(${await dataUrl(url)});unicode-range:${range}}`
    )
  );
  return `${faces.join("")}:root{--font-sans:${family}}`;
}

let font: Promise<string> | null = null;

/** The app's font for a page in the sandbox, which has no network to load it from. */
function embeddedFont(): Promise<string> {
  font ??= readFont().catch((err: unknown) => {
    console.error("The app's font could not be given to a page", err);
    font = null;
    return "";
  });
  return font;
}

/** What makes a page in the sandbox look like the app around it. */
export async function pageAppearance(): Promise<string> {
  const embedded = await embeddedFont();
  const { variables } = hostAppearance();
  const declared = Object.entries(variables)
    .map(([variable, value]) => `${variable}:${value}`)
    .join(";");
  return `:root{${declared}}${embedded}`;
}
