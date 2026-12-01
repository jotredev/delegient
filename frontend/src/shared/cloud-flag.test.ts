import { describe, expect, it } from "vitest";
import { isCloudFlagOn, parseCloudFlag } from "../../../packages/shared/cloud/cloud-flag";

describe("parseCloudFlag", () => {
	it("is off when unset or empty", () => {
		expect(parseCloudFlag(undefined)).toBe("off");
		expect(parseCloudFlag("")).toBe("off");
		expect(parseCloudFlag("  ")).toBe("off");
	});
	it("accepts on and off in any case", () => {
		expect(parseCloudFlag("on")).toBe("on");
		expect(parseCloudFlag(" ON ")).toBe("on");
		expect(parseCloudFlag("Off")).toBe("off");
	});
	it("rejects anything else, naming the variable", () => {
		expect(() => parseCloudFlag("yes")).toThrow(/VITE_DELEGIENT_CLOUD/);
		expect(() => parseCloudFlag("1", "EXPO_PUBLIC_DELEGIENT_CLOUD")).toThrow(/EXPO_PUBLIC_DELEGIENT_CLOUD/);
	});
	it("only on enables Cloud", () => {
		expect(isCloudFlagOn("on")).toBe(true);
		expect(isCloudFlagOn("off")).toBe(false);
	});
});
