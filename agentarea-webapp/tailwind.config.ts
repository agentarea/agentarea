import type { Config } from "tailwindcss";

type TextScale = "title" | "section" | "body" | "compact" | "caption" | "meta" | "annotation";

function typography(
  scale: TextScale,
  weight: 400 | 500 | 600 | 700
): [string, { lineHeight: string; fontWeight: string }] {
  return [
    `var(--font-size-${scale})`,
    { lineHeight: `var(--line-height-${scale})`, fontWeight: String(weight) },
  ];
}

const color = (name: string) => `hsl(var(--${name}) / <alpha-value>)`;

export default {
  darkMode: ["class"],
  content: [
    "./src/pages/**/*.{js,ts,jsx,tsx,mdx}",
    "./src/components/**/*.{js,ts,jsx,tsx,mdx}",
    "./src/app/**/*.{js,ts,jsx,tsx,mdx}",
  ],
  theme: {
    extend: {
      colors: {
        layoutBackground: color("layout-background"),
        background: color("background"),
        foreground: color("foreground"),
        text: color("text"),
        chatBackground: color("chat-background"),
        card: {
          DEFAULT: color("card"),
          foreground: color("card-foreground"),
        },
        popover: {
          DEFAULT: color("popover"),
          foreground: color("popover-foreground"),
        },
        primary: {
          DEFAULT: color("primary"),
          foreground: color("primary-foreground"),
          hover: color("primary-hover"),
        },
        "brand-action": {
          DEFAULT: color("brand-action"),
          foreground: color("brand-action-foreground"),
          hover: color("brand-action-hover"),
        },
        secondary: {
          DEFAULT: color("secondary"),
          foreground: color("secondary-foreground"),
        },
        muted: {
          DEFAULT: color("muted"),
          foreground: color("muted-foreground"),
        },
        accent: {
          DEFAULT: color("accent"),
          foreground: color("accent-foreground"),
          hover: color("accent-hover"),
          subtle: color("accent-subtle"),
          "subtle-foreground": color("accent-subtle-foreground"),
        },
        link: color("link"),
        destructive: {
          DEFAULT: color("destructive"),
          foreground: color("destructive-foreground"),
        },
        status: {
          success: color("status-success"),
          info: color("status-info"),
          attention: color("status-attention"),
          danger: color("status-danger"),
        },
        border: color("border"),
        sidebar: {
          DEFAULT: color("sidebar-background"),
          foreground: color("sidebar-foreground"),
          primary: color("sidebar-primary"),
          "primary-foreground": color("sidebar-primary-foreground"),
          accent: color("sidebar-accent"),
          "accent-foreground": color("sidebar-accent-foreground"),
          border: color("sidebar-border"),
          ring: color("sidebar-ring"),
        },
        input: color("input"),
        ring: color("ring"),
        chart: {
          "1": color("chart-1"),
          "2": color("chart-2"),
          "3": color("chart-3"),
          "4": color("chart-4"),
          "5": color("chart-5"),
        },
      },
      fontFamily: {
        sans: ["var(--font-sans)"],
        mono: ["var(--font-mono)"],
      },
      fontSize: {
        "page-title": typography("title", 700),
        "section-title": typography("section", 600),
        body: typography("body", 400),
        compact: typography("compact", 400),
        control: typography("compact", 500),
        caption: typography("caption", 400),
        meta: typography("meta", 500),
        annotation: typography("annotation", 500),
      },
      borderRadius: {
        lg: "var(--radius)",
        md: "calc(var(--radius) - 2px)",
        sm: "calc(var(--radius) - 4px)",
      },
      keyframes: {
        "ba-shine": {
          "0%": { left: "-45%", opacity: "0" },
          "6%": { opacity: "1" },
          "31%": { left: "120%", opacity: "0" },
          "100%": { left: "-45%", opacity: "0" },
        },
        "accordion-down": {
          from: {
            height: "0",
          },
          to: {
            height: "var(--radix-accordion-content-height)",
          },
        },
        "accordion-up": {
          from: {
            height: "var(--radix-accordion-content-height)",
          },
          to: {
            height: "0",
          },
        },
      },
      animation: {
        "ba-shine": "ba-shine 2.9s cubic-bezier(0.4,0,0.2,1) infinite",
        "accordion-down": "accordion-down 0.2s ease-out",
        "accordion-up": "accordion-up 0.2s ease-out",
      },
      boxShadow: {
        card: "0 2px 10px hsl(var(--palette-neutral-975) / 0.04)",
        "inner-strong-md": "inset 0 4px 12px 0 hsl(var(--palette-neutral-975) / 0.15)",
        "inner-strong-lg": "inset 0 6px 16px 0 hsl(var(--palette-neutral-975) / 0.12)",
      },
    },
  },
  plugins: [require("tailwindcss-animate")],
} satisfies Config;
