import type { McpUiStyles } from "@modelcontextprotocol/ext-apps";

export const MCP_UI_STYLE_TOKEN_NAMES = [
  "--background",
  "--foreground",
  "--card",
  "--card-foreground",
  "--muted",
  "--muted-foreground",
  "--link",
  "--status-danger",
  "--status-success",
  "--status-attention",
  "--border",
  "--ring",
  "--font-size-caption",
  "--font-size-compact",
  "--font-size-body",
  "--font-size-section",
  "--font-size-title",
  "--line-height-caption",
  "--line-height-compact",
  "--line-height-body",
  "--line-height-section",
  "--line-height-title",
  "--font-sans",
  "--font-mono",
] as const;

export type CssTokenValues = Readonly<Record<string, string>>;

const FALLBACK_SANS =
  "Inter, ui-sans-serif, system-ui, -apple-system, 'Segoe UI', sans-serif";
const FALLBACK_MONO = "ui-monospace, 'SF Mono', Menlo, Consolas, monospace";

function tokenValue(tokens: CssTokenValues, name: string): string | undefined {
  const value = tokens[name]?.trim();
  return value || undefined;
}

function hslToken(
  tokens: CssTokenValues,
  name: string,
  fallback: string,
  alpha?: number
): string {
  const value = tokenValue(tokens, name) ?? fallback;
  const triplet =
    value.startsWith("hsl(") && value.endsWith(")")
      ? value.slice(4, -1)
      : value;
  return alpha === undefined ? `hsl(${triplet})` : `hsl(${triplet} / ${alpha})`;
}

function fontToken(
  tokens: CssTokenValues,
  name: string,
  fallback: string
): string {
  return tokenValue(tokens, name) ?? fallback;
}

/**
 * Convert a snapshot of AgentArea CSS custom properties into MCP Apps host
 * style variables. Keeping the snapshot as an argument makes this mapping
 * deterministic and independent of the DOM, while the caller can refresh it
 * whenever the resolved theme changes.
 */
export function mcpUiStyleVariablesFromTokens(
  tokens: CssTokenValues
): McpUiStyles {
  const background = hslToken(tokens, "--background", "hsl(240 20% 99.0196078%)");
  const foreground = hslToken(tokens, "--foreground", "hsl(222.8571429 12.7272727% 10.7843137%)");
  const card = hslToken(tokens, "--card", background);
  const muted = hslToken(tokens, "--muted", "hsl(216 17.2413793% 94.3137255%)");
  const mutedForeground = hslToken(
    tokens,
    "--muted-foreground",
    "hsl(216.6666667 9.375% 37.6470588%)"
  );
  const info = hslToken(tokens, "--link", "hsl(222.7272727 56.8965517% 45.4901961%)");
  const danger = hslToken(tokens, "--status-danger", "hsl(353.79 67.44% 42.16%)");
  const border = hslToken(tokens, "--border", "hsl(217.5 14.2857143% 89.0196078%)");
  const ring = hslToken(tokens, "--ring", foreground);
  const success = hslToken(tokens, "--status-success", "hsl(157.98 87.2% 24.51%)");
  const attention = hslToken(tokens, "--status-attention", foreground);

  return {
    "--color-background-primary": background,
    "--color-background-secondary": card,
    "--color-background-tertiary": muted,
    "--color-background-inverse": foreground,
    "--color-background-ghost": "transparent",
    "--color-background-info": hslToken(tokens, "--link", info, 0.08),
    "--color-background-danger": hslToken(
      tokens,
      "--status-danger",
      danger,
      0.08
    ),
    "--color-background-success": hslToken(tokens, "--status-success", success, 0.08),
    "--color-background-warning": hslToken(tokens, "--status-attention", attention, 0.08),
    "--color-background-disabled": muted,

    "--color-text-primary": foreground,
    "--color-text-secondary": mutedForeground,
    "--color-text-tertiary": mutedForeground,
    "--color-text-inverse": background,
    "--color-text-ghost": mutedForeground,
    "--color-text-info": info,
    "--color-text-danger": danger,
    "--color-text-success": success,
    "--color-text-warning": attention,
    "--color-text-disabled": mutedForeground,

    "--color-border-primary": border,
    "--color-border-secondary": border,
    "--color-border-tertiary": muted,
    "--color-border-inverse": foreground,
    "--color-border-ghost": "transparent",
    "--color-border-info": hslToken(tokens, "--link", info, 0.3),
    "--color-border-danger": hslToken(
      tokens,
      "--status-danger",
      danger,
      0.3
    ),
    "--color-border-success": hslToken(tokens, "--status-success", success, 0.3),
    "--color-border-warning": hslToken(tokens, "--status-attention", attention, 0.3),
    "--color-border-disabled": muted,

    "--color-ring-primary": ring,
    "--color-ring-secondary": mutedForeground,
    "--color-ring-inverse": background,
    "--color-ring-info": info,
    "--color-ring-danger": danger,
    "--color-ring-success": success,
    "--color-ring-warning": attention,

    "--font-sans": fontToken(tokens, "--font-sans", FALLBACK_SANS),
    "--font-mono": fontToken(tokens, "--font-mono", FALLBACK_MONO),
    "--font-weight-normal": "400",
    "--font-weight-medium": "500",
    "--font-weight-semibold": "600",
    "--font-weight-bold": "700",

    "--font-text-xs-size": tokenValue(tokens, "--font-size-caption") ?? "0.75rem",
    "--font-text-sm-size": tokenValue(tokens, "--font-size-compact") ?? "0.8125rem",
    "--font-text-md-size": tokenValue(tokens, "--font-size-body") ?? "0.875rem",
    "--font-text-lg-size": tokenValue(tokens, "--font-size-section") ?? "1rem",
    "--font-heading-xs-size": tokenValue(tokens, "--font-size-caption") ?? "0.75rem",
    "--font-heading-sm-size": tokenValue(tokens, "--font-size-compact") ?? "0.8125rem",
    "--font-heading-md-size": tokenValue(tokens, "--font-size-body") ?? "0.875rem",
    "--font-heading-lg-size": tokenValue(tokens, "--font-size-section") ?? "1rem",
    "--font-heading-xl-size": tokenValue(tokens, "--font-size-title") ?? "1.25rem",
    "--font-heading-2xl-size": tokenValue(tokens, "--font-size-title") ?? "1.25rem",
    "--font-heading-3xl-size": tokenValue(tokens, "--font-size-title") ?? "1.25rem",
    "--font-text-xs-line-height": tokenValue(tokens, "--line-height-caption") ?? "1rem",
    "--font-text-sm-line-height": tokenValue(tokens, "--line-height-compact") ?? "1.125rem",
    "--font-text-md-line-height": tokenValue(tokens, "--line-height-body") ?? "1.25rem",
    "--font-text-lg-line-height": tokenValue(tokens, "--line-height-section") ?? "1.5rem",
    "--font-heading-xs-line-height": tokenValue(tokens, "--line-height-caption") ?? "1rem",
    "--font-heading-sm-line-height": tokenValue(tokens, "--line-height-compact") ?? "1.125rem",
    "--font-heading-md-line-height": tokenValue(tokens, "--line-height-body") ?? "1.25rem",
    "--font-heading-lg-line-height": tokenValue(tokens, "--line-height-section") ?? "1.5rem",
    "--font-heading-xl-line-height": tokenValue(tokens, "--line-height-title") ?? "1.75rem",
    "--font-heading-2xl-line-height": tokenValue(tokens, "--line-height-title") ?? "1.75rem",
    "--font-heading-3xl-line-height": tokenValue(tokens, "--line-height-title") ?? "1.75rem",

    "--border-radius-xs": "2px",
    "--border-radius-sm": "4px",
    "--border-radius-md": "6px",
    "--border-radius-lg": "8px",
    "--border-radius-xl": "12px",
    "--border-radius-full": "9999px",
    "--border-width-regular": "1px",
    "--shadow-hairline": "0 1px 2px 0 rgb(0 0 0 / 0.04)",
    "--shadow-sm": "0 2px 10px rgb(0 0 0 / 0.04)",
    "--shadow-md":
      "0 4px 6px -1px rgb(0 0 0 / 0.1), 0 2px 4px -2px rgb(0 0 0 / 0.1)",
    "--shadow-lg":
      "0 10px 15px -3px rgb(0 0 0 / 0.1), 0 4px 6px -4px rgb(0 0 0 / 0.1)",
  };
}
