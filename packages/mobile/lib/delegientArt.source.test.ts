import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { DELEGIENT_BATON, DELEGIENT_BODY, DELEGIENT_OUTLINE } from "./delegientArt";

const logo = readFileSync(new URL("../../../frontend/src/renderer/components/DelegientLogo.tsx", import.meta.url), "utf8");

it("draws the Delegient mark with the helmet and baton of the desktop logo", () => {
	expect(logo).toContain(`d="${DELEGIENT_OUTLINE}"`);
	expect(DELEGIENT_BODY).toContain(`d="${DELEGIENT_OUTLINE}"`);
	expect(logo).toContain('d="M2 10.8L5.4 0.8"');
	expect(DELEGIENT_BATON).toContain('d="M2 10.8L5.4 0.8"');
});

it("keeps every dot and the earpiece of the desktop logo", () => {
	const dots = [...logo.matchAll(/<circle(?: data-logo-part="[\w-]+")? cx="([\d.]+)" cy="([\d.]+)" r="([\d.]+)"/g)];
	expect(dots).toHaveLength(6);
	for (const m of dots) {
		expect(DELEGIENT_BODY).toContain(`<circle cx="${m[1]}" cy="${m[2]}" r="${m[3]}"`);
	}
	expect(logo).toMatch(/<rect(?: data-logo-part="[\w-]+")? x="16\.6" y="8\.8" width="2\.4" height="4\.4" rx="1"/);
	expect(DELEGIENT_BODY).toContain('<rect x="16.6" y="8.8" width="2.4" height="4.4" rx="1"');
});

it("uses the team colours of the desktop logo", () => {
	for (const color of ["#3fd8f2", "#ffb02e", "#ff4fb3"]) {
		expect(logo).toContain(color);
		expect(DELEGIENT_BODY).toContain(color);
	}
});
