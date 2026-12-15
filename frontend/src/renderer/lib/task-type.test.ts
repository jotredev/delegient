import { describe, expect, it } from "vitest";
import { isTaskType, TASK_TYPES, taskTypeLabel } from "./task-type";

const t = (key: string) => `t:${key}`;

describe("task types", () => {
	it("lists the six types in the order the menus show them", () => {
		expect(TASK_TYPES).toEqual(["feat", "fix", "refactor", "docs", "chore", "test"]);
	});

	it("labels a type through its message key", () => {
		expect(taskTypeLabel(t as never, "fix")).toBe("t:taskType.fix");
	});

	it("has no label for an untyped session", () => {
		expect(taskTypeLabel(t as never, undefined)).toBeUndefined();
	});

	it("recognises only known types", () => {
		expect(isTaskType("feat")).toBe(true);
		expect(isTaskType("bug")).toBe(false);
		expect(isTaskType(undefined)).toBe(false);
	});
});
