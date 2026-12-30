/**
 * An idea's Markdown outside the app. The daemon keeps its own copy under an
 * internal name and rewrites it from its database, so "open" and "reveal" hand
 * over a fresh copy named after the idea instead: changes made to that copy
 * stay in it.
 */

import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import type { Dialog, IpcMain } from "electron";
import { AoError } from "../../../packages/shared/telemetry/ao-error";
import { PLANNING_DOCUMENT_CHANNEL, type PlanningDocumentRequest, type PlanningDocumentResult } from "../shared/planning-document";

export type PlanningDocumentIpcDeps = {
	ipcMain: Pick<IpcMain, "handle">;
	dialog: Pick<Dialog, "showSaveDialog">;
	downloadsDirectory: () => string;
	/** Where the copies to open or reveal go; under AO's own data folder. */
	exportsDirectory: string;
	openPath: (filePath: string) => Promise<string>;
	showItemInFolder: (filePath: string) => void;
};

function safeName(value: string, fallback: string): string {
	const name = value
		// eslint-disable-next-line no-control-regex
		.replace(/[\\/:*?"<>|\u0000-\u001f]+/g, " ")
		.replace(/\s+/g, " ")
		.replace(/^[. ]+|[. ]+$/g, "")
		.slice(0, 80)
		.trim();
	return name || fallback;
}

function parseRequest(input: unknown): PlanningDocumentRequest {
	const request = input as Partial<PlanningDocumentRequest> | undefined;
	const { action, ideaId, title, content } = request ?? {};
	if (
		(action !== "save" && action !== "open" && action !== "reveal") ||
		typeof ideaId !== "string" || typeof title !== "string" || typeof content !== "string"
	) {
		throw new AoError("PLANNING_DOCUMENT_REQUEST_INVALID", "Unknown planning document request");
	}
	return { action, ideaId, title, content };
}

export function registerPlanningDocumentIpc(deps: PlanningDocumentIpcDeps): void {
	deps.ipcMain.handle(PLANNING_DOCUMENT_CHANNEL, async (_event, input: unknown): Promise<PlanningDocumentResult> => {
		const { action, ideaId, title, content } = parseRequest(input);
		const fileName = `${safeName(title, "idea")}.md`;
		if (action === "save") {
			const { canceled, filePath } = await deps.dialog.showSaveDialog({
				defaultPath: path.join(deps.downloadsDirectory(), fileName),
				filters: [{ name: "Markdown", extensions: ["md"] }],
			});
			if (canceled || !filePath) return { done: false };
			await writeFile(filePath, content, "utf8");
			return { done: true };
		}
		const folder = path.join(deps.exportsDirectory, safeName(ideaId, "idea"));
		const filePath = path.join(folder, fileName);
		await mkdir(folder, { recursive: true });
		await writeFile(filePath, content, "utf8");
		if (action === "reveal") {
			deps.showItemInFolder(filePath);
		} else {
			const failure = await deps.openPath(filePath);
			if (failure) throw new AoError("PLANNING_DOCUMENT_OPEN_FAILED", failure);
		}
		return { done: true };
	});
}
