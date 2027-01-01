import { expect, it } from "vitest";
import { inProjectConfigQueue } from "./project-config-queue";

it("runs one save of a project at a time, past a failed one", async () => {
	const order: string[] = [];
	let release = () => {};
	const first = inProjectConfigQueue("p", async () => {
		await new Promise<void>((resolve) => (release = resolve));
		order.push("first");
		throw new Error("rejected");
	});
	const second = inProjectConfigQueue("p", async () => order.push("second"));
	await inProjectConfigQueue("other", async () => order.push("other project"));
	release();
	await expect(first).rejects.toThrow("rejected");
	await second;
	expect(order).toEqual(["other project", "first", "second"]);
});
