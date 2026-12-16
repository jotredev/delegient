import type { components } from "../../api/schema";
import type { MessageKey } from "../i18n/messages";

/** What a worker's task is: the daemon's `taskType` on a session and on a create request. */
export type TaskType = NonNullable<components["schemas"]["ControllersSessionView"]["taskType"]>;

/** The types in the order menus list them. */
export const TASK_TYPES: readonly TaskType[] = ["feat", "fix", "refactor", "docs", "chore", "test"];

export function isTaskType(value: unknown): value is TaskType {
	return typeof value === "string" && (TASK_TYPES as readonly string[]).includes(value);
}

type Translate = (key: MessageKey) => string;

/** The word the app shows for a type, or nothing for an untyped session. */
export function taskTypeLabel(t: Translate, type: TaskType | undefined): string | undefined {
	return type ? t(`taskType.${type}`) : undefined;
}
