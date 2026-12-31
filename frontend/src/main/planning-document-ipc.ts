/**
 * An idea's Markdown outside the app. The daemon keeps its own copy under an
 * internal name and rewrites it from its database, so "open" and "reveal" hand
 * over a copy named after the idea instead: changes made to that copy stay in
 * it, and a newer document goes to a file of its own beside it.
 */

import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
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

/** The last copy written for an idea, and the document it was written from. */
const LAST_EXPORT = ".last-export.json";

const digest = (content: string) => createHash("sha256").update(content).digest("hex");

async function readIfThere(filePath: string): Promise<string | undefined> {
	try {
		return await readFile(filePath, "utf8");
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code === "ENOENT") return undefined;
		throw error;
	}
}

/**
 * The file to hand over: the copy already there while the document is the one it
 * was written from, otherwise a file holding the document. Never writes over one.
 */
async function exportCopy(folder: string, name: string, content: string): Promise<string> {
	const marker = path.join(folder, LAST_EXPORT);
	const source = digest(content);
	await mkdir(folder, { recursive: true });
	const record = await readIfThere(marker);
	if (record) {
		const last = JSON.parse(record) as { file: string; source: string };
		const filePath = path.join(folder, path.basename(last.file));
		if (last.source === source && (await readIfThere(filePath)) !== undefined) return filePath;
	}
	for (let copy = 1; ; copy += 1) {
		const filePath = path.join(folder, `${name}${copy > 1 ? ` (${copy})` : ""}.md`);
		const present = await readIfThere(filePath);
		if (present !== undefined && present !== content) continue;
		if (present === undefined) await writeFile(filePath, content, { encoding: "utf8", flag: "wx" });
		await writeFile(marker, JSON.stringify({ file: path.basename(filePath), source }), "utf8");
		return filePath;
	}
}

export function registerPlanningDocumentIpc(deps: PlanningDocumentIpcDeps): void {
	deps.ipcMain.handle(PLANNING_DOCUMENT_CHANNEL, async (_event, input: unknown): Promise<PlanningDocumentResult> => {
		const { action, ideaId, title, content } = parseRequest(input);
		const name = safeName(title, "idea");
		if (action === "save") {
			const { canceled, filePath } = await deps.dialog.showSaveDialog({
				defaultPath: path.join(deps.downloadsDirectory(), `${name}.md`),
				filters: [{ name: "Markdown", extensions: ["md"] }],
			});
			if (canceled || !filePath) return { done: false };
			await writeFile(filePath, content, "utf8");
			return { done: true };
		}
		const filePath = await exportCopy(path.join(deps.exportsDirectory, safeName(ideaId, "idea")), name, content);
		if (action === "reveal") {
			deps.showItemInFolder(filePath);
		} else {
			const failure = await deps.openPath(filePath);
			if (failure) throw new AoError("PLANNING_DOCUMENT_OPEN_FAILED", failure);
		}
		return { done: true };
	});
}
