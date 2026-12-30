export const PLANNING_DOCUMENT_CHANNEL = "planning:document";

/** Save an idea's Markdown where the person picks, or open or reveal a copy of it. */
export type PlanningDocumentRequest = {
	action: "save" | "open" | "reveal";
	ideaId: string;
	title: string;
	content: string;
};

export type PlanningDocumentResult = { done: boolean };
