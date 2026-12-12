import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const renderer = join(__dirname, "..", "..");
const chartsDir = __dirname;

function sourceFiles(dir: string): string[] {
	return readdirSync(dir).flatMap((name) => {
		const path = join(dir, name);
		if (statSync(path).isDirectory()) return name === "node_modules" ? [] : sourceFiles(path);
		return /\.(ts|tsx)$/.test(name) && !/\.test\./.test(name) && !name.includes("test-utils") ? [path] : [];
	});
}

const runtimeEchartsImport = /^\s*import\s+(?!type\b)[^;]*from\s+["']echarts(\/[^"']*)?["']/m;

describe("chart module boundaries", () => {
	it("only use-echarts.ts imports ECharts at runtime, and never the full entry", () => {
		const offenders = sourceFiles(renderer).filter((file) => runtimeEchartsImport.test(readFileSync(file, "utf8")));
		expect(offenders.map((file) => file.slice(renderer.length + 1))).toEqual(["components/charts/use-echarts.ts"]);
		const hook = readFileSync(join(chartsDir, "use-echarts.ts"), "utf8");
		expect(hook).not.toMatch(/from\s+["']echarts["']/);
		expect(hook).toMatch(/from "echarts\/core"/);
	});

	it("reaches charts from product code only through the lazy exports", () => {
		const importers = sourceFiles(renderer)
			.filter((file) => !file.startsWith(chartsDir))
			.filter((file) => /components\/charts\/(TimelineChart|StackedBarChart|BaseChart|use-echarts)"/.test(readFileSync(file, "utf8")));
		expect(importers.map((file) => file.slice(renderer.length + 1))).toEqual([]);
	});

	it("keeps the option builders free of ECharts at runtime", () => {
		for (const file of sourceFiles(join(renderer, "lib", "charts"))) {
			expect(readFileSync(file, "utf8"), file).not.toMatch(runtimeEchartsImport);
		}
	});
});
