import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const tokensCss = readFileSync(resolve(__dirname, "../../styles/tokens.css"), "utf8");
const stylesCss = readFileSync(resolve(__dirname, "../styles.css"), "utf8");

/** Declarations of the first top-level rule whose selector list is exactly `selector` or starts with it. */
export function declarations(css: string, selector: string): Record<string, string> {
  const stripped = css.replace(/\/\*[\s\S]*?\*\//g, "");
  const result: Record<string, string> = {};
  const rulePattern = /([^{}]+)\{([^{}]*)\}/g;
  for (const match of stripped.matchAll(rulePattern)) {
    const selectors = match[1].split(",").map((part) => part.trim());
    if (!selectors.includes(selector)) continue;
    for (const declaration of match[2].split(";")) {
      const colon = declaration.indexOf(":");
      if (colon < 0) continue;
      const name = declaration.slice(0, colon).trim();
      if (name.startsWith("--")) result[name] = declaration.slice(colon + 1).trim().replace(/\s+/g, " ");
    }
  }
  return result;
}

const dark = declarations(tokensCss, ":root");
const light = declarations(tokensCss, ':root[data-theme="light"]');

describe("foundation tokens: surfaces and colors", () => {
  it("uses RapidAuth surfaces in dark", () => {
    expect(dark["--frame"]).toBe("#0d0d0e");
    expect(dark["--card"]).toBe("#18191c");
    expect(dark["--flyout"]).toBe("#222327");
    expect(dark["--piece"]).toBe("#2a2b30");
    expect(dark["--segmented"]).toBe("#1f2024");
    expect(dark["--row-hover"]).toBe("#202124");
    expect(dark["--border"]).toBe("#34353a");
  });

  it("uses RapidAuth surfaces in light", () => {
    expect(light["--frame"]).toBe("#ececec");
    expect(light["--card"]).toBe("#f6f6f6");
    expect(light["--flyout"]).toBe("#ffffff");
    expect(light["--segmented"]).toBe("#ececee");
    expect(light["--border"]).toBe("#dcdcde");
  });

  it("maps Delegient's layers onto RapidAuth's: window on the frame, content on a panel, pieces inside", () => {
    for (const block of [dark, light]) {
      expect(block["--color-bg-sidebar"]).toBe("var(--frame)");
      expect(block["--color-bg-primary"]).toBe("var(--card)");
      expect(block["--color-bg-secondary"]).toBe("var(--piece)");
      expect(block["--color-interactive-hover"]).toBe("var(--piece)");
    }
  });

  it("draws no box border around the center panel", () => {
    expect(stylesCss).toMatch(/@utility center-panel-surface \{[^}]*border: 1px solid transparent;/);
  });

  it("has no shadows", () => {
    for (const block of [dark, light]) {
      for (const name of ["--elevation-sm", "--elevation-md", "--elevation-lg", "--elevation-xl"]) {
        expect(block[name]).toBe("none");
      }
    }
  });

  it("exposes the new surfaces to Tailwind", () => {
    for (const line of [
      "--color-frame: var(--frame)",
      "--color-piece: var(--piece)",
      "--color-flyout: var(--flyout)",
      "--color-segmented: var(--segmented)",
      "--color-row-hover: var(--row-hover)",
    ]) {
      expect(stylesCss).toContain(line);
    }
  });
});

describe("foundation tokens: type, radii and transition", () => {
  it("never goes below 12px", () => {
    const sizes = Object.entries(dark).filter(([name]) => name.startsWith("--font-size-"));
    expect(sizes.length).toBeGreaterThan(10);
    for (const [name, value] of sizes) {
      const px = /^([\d.]+)px$/.exec(value);
      if (px) expect(Number(px[1]), name).toBeGreaterThanOrEqual(12);
    }
  });

  it("uses the agreed scale", () => {
    expect(dark["--font-size-sm"]).toBe("13px");
    expect(dark["--font-size-md"]).toBe("15px");
    expect(dark["--font-size-body"]).toBe("16px");
    expect(dark["--font-size-heading"]).toBe("24px");
    expect(dark["--font-size-settings-title"]).toBe("30px");
  });

  it("maps Tailwind base to 16px body text", () => {
    expect(stylesCss).toContain("--text-base: var(--font-size-body)");
  });

  it("loads only weights 400 and 500", () => {
    expect(dark["--font-weight-medium"]).toBe("500");
    expect(dark["--font-weight-semibold"]).toBe("500");
    expect(dark["--font-weight-bold"]).toBe("500");
  });

  it("uses Geist on every platform", () => {
    expect(declarations(tokensCss, ':root[data-ao-platform="darwin"]')["--font-family-base"]).toBeUndefined();
    expect(dark["--font-family-base"]).toContain("Geist");
  });

  it("uses RapidAuth radii and transition", () => {
    expect(dark["--radius"]).toBe("0.5rem");
    expect(dark["--radius-panel"]).toBe("18px");
    expect(stylesCss).toContain("--default-transition-duration: 120ms");
  });
});

describe("foundation tokens: icons follow the text", () => {
  it("sizes inline icons 3px over their text (15 → 18, 13 → 16)", () => {
    expect(dark["--icon-size"]).toBe("calc(1em + 3px)");
    expect(stylesCss).toMatch(/svg\.icon:not\([^)]*\.size-full[^)]*\) \{[^}]*width: var\(--icon-size\);[^}]*height: var\(--icon-size\);/);
  });
});

describe("foundation tokens: sidebar rows and settings groups", () => {
  it("selects sidebar rows like RapidAuth (panel tone in dark, white in light) and hovers with half", () => {
    const sidebar = declarations(stylesCss, '[data-sidebar="sidebar"]');
    expect(sidebar["--bridge-interactive-hover"]).toBe("var(--sidebar-row-hover)");
    expect(sidebar["--bridge-interactive-active"]).toBe("var(--sidebar-row-active)");
    expect(sidebar["--color-interactive-hover"]).toBe("var(--sidebar-row-hover)");
    expect(sidebar["--color-interactive-active"]).toBe("var(--sidebar-row-active)");
    expect(dark["--sidebar-row-active"]).toBe("var(--card)");
    expect(dark["--sidebar-row-hover"]).toBe("color-mix(in srgb, var(--card) 50%, transparent)");
    expect(light["--sidebar-row-active"]).toBe("#ffffff");
    expect(light["--sidebar-row-hover"]).toBe("color-mix(in srgb, #ffffff 50%, transparent)");
  });

  it("draws no edge around the chat composer, with or without a tray", () => {
    expect(stylesCss).not.toMatch(/\[data-composer-tray\] \.cursor-chat-composer \{[^}]*box-shadow: 0 0 0 1px/);
    expect(stylesCss).not.toMatch(/\.chat-composer-tasks \+ \.cursor-chat-composer \{[^}]*box-shadow: 0 0 0 1px/);
  });

  it("draws settings groups one quiet step over the panel", () => {
    expect(dark["--group"]).toBe("#1f2024");
    expect(light["--group"]).toBe("#ffffff");
    expect(stylesCss).toMatch(/\.settings-grouped-rows \{[^}]*background-color: var\(--group\);/);
  });
});

describe("foundation tokens: containers without separators", () => {
  it("rounds groups at 14px and draws no lines between their rows (RapidAuth links block)", () => {
    expect(dark["--radius-group"]).toBe("18px");
    expect(stylesCss).toMatch(/@layer components \{\s*\.settings-grouped-rows \{[^}]*border-radius: var\(--radius-group\);/);
    expect(stylesCss).not.toMatch(/\.settings-grouped-rows > \* \+ \*/);
    expect(stylesCss).not.toContain(".group-divide");
    expect(stylesCss).not.toContain("html[data-new-desktop-ui] .settings-grouped-rows {");
  });
});

describe("foundation tokens: list rows", () => {
  it("hovers list rows softer than the selected row", () => {
    expect(dark["--list-row-active"]).toBe("var(--flyout-accent)");
    expect(dark["--list-row-hover"]).toBe("color-mix(in srgb, var(--flyout-accent) 50%, transparent)");
  });
});

describe("foundation tokens: one symmetric scale for rows, lists and search", () => {
  it("sizes rows like RapidAuth's sidebar link and nests them concentrically", () => {
    expect(dark["--size-row"]).toBe("44px");
    expect(dark["--radius-row"]).toBe("12px");
    expect(dark["--row-inset-x"]).toBe("14px");
    expect(dark["--list-inset"]).toBe("6px");
    expect(dark["--size-search"]).toBe("40px");
    // 12px row radius + 6px list inset = the 18px container radius.
    expect(dark["--radius-group"]).toBe("18px");
    expect(stylesCss).toMatch(/\.list-surface \{[^}]*gap: var\(--list-inset\);[^}]*padding: var\(--list-inset\);[^}]*border-radius: var\(--radius-group\);/);
    expect(stylesCss).toMatch(/\.list-row \{[^}]*min-height: var\(--size-row\);[^}]*padding-inline: var\(--row-inset-x\);[^}]*border-radius: var\(--radius-row\);/);
    expect(stylesCss).toMatch(/\.search-field \{[^}]*height: var\(--size-search\);[^}]*padding-inline: var\(--row-inset-x\);[^}]*border-radius: var\(--radius-row\);/);
  });
});

describe("foundation tokens: floating surfaces", () => {
  it("lifts menus, selects and popovers with RapidAuth's soft shadow, the only shadow allowed", () => {
    expect(dark["--shadow-flyout"]).toBe("0 12px 32px -8px rgb(0 0 0 / 0.55), 0 2px 8px rgb(0 0 0 / 0.35)");
    expect(light["--shadow-flyout"]).toBe("0 12px 32px -8px rgb(0 0 0 / 0.14), 0 2px 8px rgb(0 0 0 / 0.06)");
    expect(stylesCss).toMatch(/:is\(\[role="menu"\], \[role="listbox"\], \[data-slot="select-content"\], \.settings-menu-surface, \[data-slot="popover-content"\]\) \{[^}]*box-shadow: var\(--shadow-flyout\);/);
    // A focused floating surface keeps its shadow: the focus reset that clears ring shadows
    // must skip it, or the menu's shadow blinks whenever the pointer crosses a row gap.
    expect(stylesCss).toMatch(/:focus-visible:not\(:is\(\[role="menu"\], \[role="listbox"\], \[data-slot="select-content"\], \.settings-menu-surface, \[data-slot="popover-content"\]\)\) \{\s*box-shadow: none !important;/);
    expect(stylesCss).not.toMatch(/(^|\n):focus-visible \{\s*box-shadow: none !important;/);
  });
});

describe("foundation tokens: keyboard focus", () => {
  it("draws one inset ring for keyboard focus only, never on text fields or menu options", () => {
    // Containers focused by code (an opened menu, a dialog) are not keyboard stops: no ring.
    expect(stylesCss).toContain('[cmdk-input], [tabindex="-1"], [role="menu"], [role="listbox"], [role="dialog"], [role="alertdialog"]) {');
    expect(stylesCss).toMatch(/\[role="alertdialog"\]\) \{[^}]*outline: 2px solid var\(--ring\) !important;[^}]*outline-offset: -2px !important;/);
  });
});

describe("foundation tokens: menu rows", () => {
  it("marks the chosen menu row stronger than the hovered one", () => {
    expect(dark["--menu-row-hover"]).toBe("var(--flyout-accent)");
    expect(dark["--menu-row-active"]).toBe("color-mix(in srgb, var(--foreground) 12%, var(--flyout))");
    // Light stays soft on white (RapidAuth): hover a breath, active the segmented grey.
    expect(light["--menu-row-hover"]).toBe("#f5f5f6");
    expect(light["--menu-row-active"]).toBe("#ececee");
  });
});

describe("foundation tokens: no visible scrollbars", () => {
  it("hides every scrollbar while keeping the scroll", () => {
    expect(stylesCss).toMatch(/\*,\s*\*::before,\s*\*::after \{[^}]*scrollbar-width: none !important;/);
    expect(stylesCss).toMatch(/::-webkit-scrollbar \{[^}]*display: none !important;/);
  });
});

describe("foundation tokens: controls", () => {
  it("uses a 10px control radius and borderless settings inputs in both themes", () => {
    expect(dark["--radius-control"]).toBe("10px");
    for (const theme of [dark, light]) {
      expect(theme["--color-bg-settings-input"]).toBe("var(--piece)");
      expect(theme["--color-border-settings-input"]).toBe("transparent");
    }
  });

  it("keeps pieces visible on the white group in light", () => {
    expect(stylesCss).toMatch(
      /:root\[data-theme="light"\] :is\(\.settings-grouped-rows, \.list-surface\) \{[^}]*--piece: var\(--segmented\);/,
    );
  });

  it("derives the overlay radii from the symmetric scale", () => {
    const overlay = declarations(stylesCss, "html[data-new-desktop-ui]");
    expect(overlay["--radius-overlay-row"]).toBe("var(--radius-row)");
    expect(overlay["--radius-overlay"]).toBe("calc(var(--radius-row) + var(--list-inset))");
  });
});
