// @vitest-environment node
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { registerPlanningDocumentIpc } from "./planning-document-ipc";
import type { PlanningDocumentRequest } from "../shared/planning-document";

const content = "# Dictado por voz\n\n¿Qué hacemos con el audio? — «sí», ñandú 中文\n\n## Falta decidir\n\n- ¿Borrarlo?\n";

describe("planning document ipc", () => {
	let directory: string;
	let invoke: (request: unknown) => Promise<unknown>;
	const dialog = { showSaveDialog: vi.fn() };
	const openPath = vi.fn(async (_path: string) => "");
	const showItemInFolder = vi.fn();

	beforeEach(async () => {
		directory = await mkdtemp(path.join(os.tmpdir(), "planning-doc-"));
		vi.clearAllMocks();
		registerPlanningDocumentIpc({
			ipcMain: { handle: (_channel, listener) => { invoke = (request) => Promise.resolve(listener({} as never, request)); } },
			dialog,
			downloadsDirectory: () => directory,
			exportsDirectory: path.join(directory, "exports"),
			openPath,
			showItemInFolder,
		});
	});
	afterEach(async () => {
		await rm(directory, { recursive: true, force: true });
	});

	const request = (action: PlanningDocumentRequest["action"], over: Partial<PlanningDocumentRequest> = {}) =>
		({ action, ideaId: "idea-1", title: "Dictado por voz", content, ...over });

	it("saves exactly the document where the person chooses", async () => {
		const target = path.join(directory, "out.md");
		dialog.showSaveDialog.mockResolvedValue({ canceled: false, filePath: target });
		expect(await invoke(request("save"))).toEqual({ done: true });
		expect(dialog.showSaveDialog).toHaveBeenCalledWith(expect.objectContaining({ defaultPath: path.join(directory, "Dictado por voz.md") }));
		expect(await readFile(target, "utf8")).toBe(content);
	});

	it("writes nothing when the save dialog is canceled", async () => {
		dialog.showSaveDialog.mockResolvedValue({ canceled: true });
		expect(await invoke(request("save"))).toEqual({ done: false });
	});

	it("opens a copy named after the idea", async () => {
		await invoke(request("open"));
		const opened = openPath.mock.calls[0][0];
		expect(opened).toBe(path.join(directory, "exports", "idea-1", "Dictado por voz.md"));
		expect(await readFile(opened, "utf8")).toBe(content);
	});

	it("reveals that copy in the file manager", async () => {
		await invoke(request("reveal"));
		expect(showItemInFolder).toHaveBeenCalledWith(path.join(directory, "exports", "idea-1", "Dictado por voz.md"));
	});

	const folder = () => path.join(directory, "exports", "idea-1");

	it.each(["open", "reveal"] as const)("never writes over the copy edited outside, on %s", async (action) => {
		const copy = path.join(folder(), "Dictado por voz.md");
		await invoke(request(action));
		await writeFile(copy, "mis notas", "utf8");
		await invoke(request(action));
		expect((action === "open" ? openPath : showItemInFolder).mock.lastCall?.[0]).toBe(copy);
		expect(await readFile(copy, "utf8")).toBe("mis notas");
	});

	it("puts a changed document beside a copy that differs, and then keeps to the new one", async () => {
		const first = path.join(folder(), "Dictado por voz.md");
		const second = path.join(folder(), "Dictado por voz (2).md");
		await invoke(request("open"));
		await writeFile(first, "mis notas", "utf8");
		await invoke(request("open", { content: "otra versión" }));
		expect(openPath.mock.lastCall?.[0]).toBe(second);
		expect(await readFile(first, "utf8")).toBe("mis notas");
		expect(await readFile(second, "utf8")).toBe("otra versión");

		await writeFile(second, "más notas", "utf8");
		await invoke(request("reveal", { content: "otra versión" }));
		expect(showItemInFolder).toHaveBeenLastCalledWith(second);
		expect(await readFile(second, "utf8")).toBe("más notas");
	});

	it("still reveals the edited current copy after an older version was handed over", async () => {
		const current = path.join(folder(), "Dictado por voz.md");
		await invoke(request("open"));
		await writeFile(current, "mis notas", "utf8");
		await invoke(request("open", { content: "versión anterior" }));
		await invoke(request("open"));
		expect(openPath.mock.lastCall?.[0]).toBe(current);
		expect(await readFile(current, "utf8")).toBe("mis notas");
	});

	it("does not replace a copy it has no record of having written", async () => {
		await invoke(request("open"));
		await rm(path.join(folder(), ".exports.json"), { force: true });
		await writeFile(path.join(folder(), "Dictado por voz.md"), "mis notas", "utf8");
		await invoke(request("open"));
		expect(openPath.mock.lastCall?.[0]).toBe(path.join(folder(), "Dictado por voz (2).md"));
		expect(await readFile(path.join(folder(), "Dictado por voz.md"), "utf8")).toBe("mis notas");
	});

	it("keeps a title or id with separators inside the exports folder", async () => {
		await invoke(request("open", { title: "../../a/b:c?", ideaId: "../x" }));
		const opened = openPath.mock.calls[0][0];
		expect(path.relative(path.join(directory, "exports"), opened).startsWith("..")).toBe(false);
		expect(path.basename(opened)).toBe("a b c.md");
	});

	it("reports what the system could not open", async () => {
		openPath.mockResolvedValueOnce("no application");
		await expect(invoke(request("open"))).rejects.toThrow("no application");
	});

	it("refuses anything else", async () => {
		await expect(invoke({ action: "delete" })).rejects.toThrow();
	});
});
