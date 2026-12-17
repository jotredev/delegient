import { describe, expect, it } from "vitest";
import { withQueryFields } from "./query-result";

function tracked<T extends object>(source: T) {
	const reads: string[] = [];
	const proxy = new Proxy(source, {
		get(target, key, receiver) {
			if (typeof key === "string") reads.push(key);
			return Reflect.get(target, key, receiver);
		},
	});
	return { proxy, reads };
}

describe("withQueryFields", () => {
	it("replaces and adds fields without reading the others from the result", () => {
		const { proxy, reads } = tracked({ data: 1, isFetching: false, status: "success" });
		const merged = withQueryFields(proxy, { data: 2, extra: "x" });
		expect(merged.data).toBe(2);
		expect(merged.extra).toBe("x");
		expect(reads).toEqual([]);
		expect(merged.status).toBe("success");
		expect(reads).toEqual(["status"]);
	});

	it("shows added fields to `in`, Object.keys and spreading, as a spread would", () => {
		const merged = withQueryFields({ data: 1, status: "success" }, { data: 2, extra: "x" });
		expect("extra" in merged).toBe(true);
		expect(Object.keys(merged).sort()).toEqual(["data", "extra", "status"]);
		expect({ ...merged }).toEqual({ data: 2, status: "success", extra: "x" });
	});
});
