import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/**
 * Some Tailwind variants compile to selectors that make Chromium restyle the
 * whole app on every DOM change: each tooltip, hover card, streamed chat line
 * and keystroke then costs 10-30 ms of style recalc. jsdom applies no
 * stylesheet, so no behaviour test can see this; pin it at the source.
 *
 * - group-has-* / peer-has-*: `:is(:where(.group):has(...) *)`. A :has() inside
 *   :is() turns every ancestor into a :has() anchor. Use the focus-visible-in-*
 *   variants in styles.css, or a plain arbitrary variant such as
 *   `[.x:has(...)>&]`.
 * - has-focus-visible: and has-[:focus-visible]: are the same :has() anchor on one
 *   element. Use the focus-visible-within: variant in styles.css.
 * - group-last, group-first, group-odd, ... and in-[...] with a structural
 *   pseudo-class: `:last-child` on any ancestor, so adding a node to <body>
 *   restyles the whole document. Match the one ancestor with child
 *   combinators instead, e.g. `[:last-child>*>&]`.
 *
 * The rule only has to exist in the stylesheet to cost this, and Tailwind
 * generates CSS for class names it finds in any file it scans, tests included.
 * So every scanned file is checked, and the samples below are escaped
 * (\u005b is "[", \u002d is "-") so Tailwind does not read them as classes.
 */

const ROOTS = [path.resolve(process.cwd(), "src"), path.resolve(process.cwd(), "../packages/product-ui/src")];

// Variant names only: suffixes such as -of-type, -last, -3 or -[2n+1] are matched after them.
const STRUCTURAL = "has|first|last|only|odd|even|empty|nth";
const FORBIDDEN = [
	new RegExp(`\\b(?:group|peer)-(?:${STRUCTURAL})(?:-[\\w-]*\\[[^\\s"'\`]*?\\]|-[\\w-]+)?(?:/[\\w-]+)?:[\\w[!-]`, "g"),
	/\bin-\[[^\s"'`\]]*(?::has\(|:first|:last|:only|:nth|:empty)[^\s"'`]*\]:[\w[!-]/g,
	// has-focus-visible / has-[:focus-visible]: compile to `X:has(:focus-visible)`; use focus-visible-within:.
	/\bhas-(?:focus-visible|\[:focus-visible\]):[\w[!-]/g,
];

function sourceFiles(directory: string): string[] {
	return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
		const absolute = path.join(directory, entry.name);
		if (entry.isDirectory()) return sourceFiles(absolute);
		if (!/\.(tsx?|jsx?|html|md)$/.test(entry.name)) return [];
		return [absolute];
	});
}

/**
 * Selectors that start at <html> or <body> and put a `:has()` in the same
 * compound (`html[data-x]:has(.y) .z`). Such a rule makes every DOM change
 * anywhere re-check the root. Parses balanced parens, brackets and quotes so
 * `:has()` inside an attribute value or a descendant part does not count.
 */
function findRootHasSelectors(css: string): string[] {
	const matches: string[] = [];
	const rootRe = /(?:^|[},;\s])(html|body)(?=[:.[#\s>+~,{]|$)/gm;
	for (const match of css.matchAll(rootRe)) {
		const start = match.index! + match[0].length - match[1]!.length;
		let i = start + match[1]!.length;
		let parenDepth = 0;
		let bracketDepth = 0;
		while (i < css.length) {
			const ch = css[i]!;
			if (ch === '"' || ch === "'") {
				i++;
				while (i < css.length && css[i] !== ch) {
					if (css[i] === "\\") i++;
					i++;
				}
				i++;
				continue;
			}
			if (ch === "[") {
				bracketDepth++;
				i++;
				continue;
			}
			if (ch === "]" && bracketDepth > 0) {
				bracketDepth--;
				i++;
				continue;
			}
			if (bracketDepth > 0) {
				i++;
				continue;
			}
			if (css.startsWith(":has(", i)) {
				matches.push(css.slice(start, i + 5));
				break;
			}
			if (ch === "(") {
				parenDepth++;
				i++;
				continue;
			}
			if (ch === ")" && parenDepth > 0) {
				parenDepth--;
				i++;
				continue;
			}
			if (parenDepth === 0 && /[\s>+~,{};]/.test(ch)) break;
			i++;
		}
	}
	return matches;
}

// `X:has(...:hover)` invalidates X's subtree on every pointer hover change.
function findHasHover(css: string): string[] {
	return [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/:has\([^)]*:hover[^)]*\)/g)].map((match) => match[0].trim());
}

// `X:has(:focus-visible)` makes every DOM change re-check X; lib/focus-visible-within.ts
// keeps `[data-focus-visible-within]` on the focused element's ancestors instead.
function findHasFocusVisible(css: string): string[] {
	return [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/:has\(\s*:focus-visible\s*\)/g)].map((match) => match[0]);
}

describe("style invalidation", () => {
	it("uses no Tailwind variant that restyles the whole app on DOM changes", () => {
		const offenders = ROOTS.flatMap(sourceFiles).flatMap((file) => {
			const source = readFileSync(file, "utf8");
			return FORBIDDEN.flatMap((pattern) => [...source.matchAll(pattern)].map((match) => `${path.relative(process.cwd(), file)}: ${match[0]}`));
		});
		expect(offenders).toEqual([]);
	});

	it("uses no root-level :has() or :is(...:has()) selectors in styles.css", () => {
		const css = readFileSync(path.resolve(process.cwd(), "src/renderer/styles.css"), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
		const isWithHas = [...css.matchAll(/:is\([^)]*:has\(/gm)].map((m) => m[0].trim());
		expect(findRootHasSelectors(css)).toEqual([]);
		expect(isWithHas).toEqual([]);
	});

	it("uses no :has(...:hover) selector in styles.css", () => {
		const css = readFileSync(path.resolve(process.cwd(), "src/renderer/styles.css"), "utf8");
		expect(findHasHover(css)).toEqual([]);
	});

	it("uses no :has(:focus-visible) selector in styles.css", () => {
		const css = readFileSync(path.resolve(process.cwd(), "src/renderer/styles.css"), "utf8");
		expect(findHasFocusVisible(css)).toEqual([]);
	});

	it("finds a :has(:focus-visible) selector", () => {
		expect(findHasFocusVisible(".a:has(:focus-visible) .b { }")).toEqual([":has(:focus-visible)"]);
		expect(findHasFocusVisible("@custom-variant x (:where(.g):has( :focus-visible ) &);")).toEqual([":has( :focus-visible )"]);
		expect(findHasFocusVisible(".a[data-focus-visible-within] .b { }")).toEqual([]);
		expect(findHasFocusVisible("/* .a:has(:focus-visible) */ .b { }")).toEqual([]);
	});

	it("finds a :has(...:hover) selector", () => {
		expect(findHasHover(".a:has(.x:hover) .b { }")).toEqual([":has(.x:hover)"]);
		expect(findHasHover(".a:has(:hover) { }")).toEqual([":has(:hover)"]);
		expect(findHasHover(".a:hover:has(.x) { }")).toEqual([]);
		expect(findHasHover("/* .a:has(.x:hover) */ .b { }")).toEqual([]);
	});

	it("uses no html:has() or body:has() arbitrary variant in components", () => {
		const offenders = ROOTS.flatMap(sourceFiles)
			.filter((file) => !/\.test\.[tj]sx?$/.test(file))
			.flatMap((file) => [...readFileSync(file, "utf8").matchAll(/\[(?:html|body)(?:\[[^\]]*\])*:has\(/g)].map((m) => `${path.relative(process.cwd(), file)}: ${m[0]}`));
		expect(offenders).toEqual([]);
	});

	it("finds a root :has() but not a descendant one", () => {
		expect(findRootHasSelectors('html[data-a="b"]:has(.x) .y { }')).toEqual(['html[data-a="b"]:has(']);
		expect(findRootHasSelectors("body:has(.x) #root { }")).toEqual(["body:has("]);
		expect(findRootHasSelectors("html[data-a] .y:has(.x) { }")).toEqual([]);
		expect(findRootHasSelectors('html[data-a=":has("] .y { }')).toEqual([]);
	});

	it("catches the forms it is meant to catch", () => {
		const hits = (value: string) => FORBIDDEN.some((pattern) => value.match(new RegExp(pattern.source)) !== null);
		expect(hits("group-has-\u005b:focus-visible]/session-row:opacity-100")).toBe(true);
		expect(hits("group-has-\u005b:focus-visible]:block")).toBe(true);
		expect(hits("group-has-data-\u005bstate=open]:opacity-100")).toBe(true);
		expect(hits("group\u002dlast/inspector-section:pb-0")).toBe(true);
		expect(hits("peer\u002dfirst:mt-0")).toBe(true);
		expect(hits("group\u002dnth-\u005b2n+1]:block")).toBe(true);
		expect(hits("group\u002dnth-last-of-type-2:block")).toBe(true);
		expect(hits("peer\u002dfirst-of-type:mt-0")).toBe(true);
		expect(hits("in-\u005btr:first-child]:pt-3")).toBe(true);
		expect(hits("has\u002dfocus-visible:outline-2")).toBe(true);
		expect(hits("has\u002d\u005b:focus-visible]:ring-2")).toBe(true);
		expect(hits("focus-visible-within:ring-2")).toBe(false);
		expect(hits("focus-visible-in-session-row:opacity-100")).toBe(false);
		expect(hits("[:last-child>*>&]:pb-0")).toBe(false);
		expect(hits("group-hover/session-row:opacity-100")).toBe(false);
		expect(hits("in-data-dragging:opacity-0")).toBe(false);
		expect(hits("has-[[data-state=open]]:opacity-100")).toBe(false);
	});

	it("paint-contains expanded sidebar section scrollers so resizes skip their rows", () => {
		const css = readFileSync(path.resolve(process.cwd(), "src/renderer/styles.css"), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
		expect(css).toMatch(/\[data-slot="sidebar"\]\[data-state="expanded"\] \[data-sidebar-section-scroller\]\s*\{[^}]*contain:\s*layout style paint;/);
	});
});
