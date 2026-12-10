import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "../../ui/tooltip";

const { state, mutateAsync, toast } = vi.hoisted(() => ({
	state: { current: undefined as unknown },
	mutateAsync: vi.fn(),
	toast: vi.fn(),
}));

vi.mock("../../../hooks/useEditorHandoff", () => ({
	useEditorHandoffState: () => state.current,
	useOpenSessionTarget: () => ({ mutateAsync, isPending: false }),
	editorHandoffErrorMessage: () => null,
}));
vi.mock("../../../stores/ui-store", () => ({ useUiStore: (select: (s: { showGlobalToast: typeof toast }) => unknown) => select({ showGlobalToast: toast }) }));

import { OpenInMenu } from "./OpenInMenu";

const handoff = (over: Record<string, unknown> = {}) => ({
	data: {
		targets: [
			{ id: "cursor", name: "Cursor", kind: "editor" },
			{ id: "kiro", name: "Kiro", kind: "editor", iconDataUrl: "data:image/png;base64,AAAA" },
			{ id: "file-manager", name: "Finder", kind: "file_manager" },
			{ id: "terminal", name: "Terminal", kind: "terminal" },
		],
		preferredEditorId: "cursor",
		workspaceAvailable: true,
	},
	isPending: false,
	refetch: vi.fn(),
	refreshTargets: vi.fn().mockResolvedValue(undefined),
	...over,
});

const show = (props: Partial<{ line: number | null; deleted: boolean }> = {}) =>
	render(
		<TooltipProvider>
			<OpenInMenu deleted={props.deleted ?? false} line={props.line === undefined ? 25 : props.line} path="backend/a.go" projectId="p" sessionId="worker-43" />
		</TooltipProvider>,
	);

beforeEach(() => {
	vi.clearAllMocks();
	state.current = handoff();
	mutateAsync.mockResolvedValue({ id: "cursor", name: "Cursor", kind: "editor" });
});

describe("OpenInMenu", () => {
	it("opens the file at its first changed line in the preferred editor", async () => {
		show();
		const main = screen.getByRole("button", { name: "Open at line 25 in Cursor" });
		await userEvent.setup().click(main);
		expect(mutateAsync).toHaveBeenCalledWith({ sessionId: "worker-43", projectId: "p", path: "backend/a.go", line: 25 });
	});

	it("opens the file without a line when none is known", async () => {
		show({ line: null });
		await userEvent.setup().click(screen.getByRole("button", { name: "Open in Cursor" }));
		expect(mutateAsync).toHaveBeenCalledWith({ sessionId: "worker-43", projectId: "p", path: "backend/a.go" });
	});

	it("lists Finder, Terminal and the installed editors, each with its own icon", async () => {
		const user = userEvent.setup();
		show();
		await user.click(screen.getByRole("button", { name: "More ways to open" }));
		const items = screen.getAllByRole("menuitem");
		expect(items.map((item) => item.textContent)).toEqual(["Finder", "Terminal", "Cursor", "Kiro", "Copy path"]);
		expect(items[3]?.querySelector("image")?.getAttribute("href")).toBe("data:image/png;base64,AAAA");
		await user.click(items[3] as HTMLElement);
		expect(mutateAsync).toHaveBeenCalledWith({ sessionId: "worker-43", projectId: "p", targetId: "kiro", path: "backend/a.go", line: 25 });
	});

	it("copies the relative path", async () => {
		const user = userEvent.setup();
		const writeText = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue(undefined);
		show();
		await user.click(screen.getByRole("button", { name: "More ways to open" }));
		await user.click(screen.getByRole("menuitem", { name: "Copy path" }));
		expect(writeText).toHaveBeenCalledWith("backend/a.go");
		expect(toast).toHaveBeenCalled();
	});

	it("disables both buttons for a deleted file and gives the reason", () => {
		show({ deleted: true });
		const reason = "The file is deleted: it cannot be opened in an editor";
		expect(screen.getByRole("button", { name: reason })).toBeDisabled();
		expect(screen.getByRole("button", { name: "More ways to open" })).toBeDisabled();
	});

	it("disables the buttons when the workspace is not available", () => {
		state.current = handoff({ data: { targets: [], preferredEditorId: "cursor", workspaceAvailable: false, unavailableReason: "Session workspace is not available." } });
		show();
		expect(screen.getByRole("button", { name: "Session workspace is not available." })).toBeDisabled();
	});

	it("tells the person when the launch fails", async () => {
		mutateAsync.mockRejectedValue(new Error("That file no longer exists."));
		show();
		await userEvent.setup().click(screen.getByRole("button", { name: "Open at line 25 in Cursor" }));
		await vi.waitFor(() => expect(toast).toHaveBeenCalledWith("Could not open the file", expect.stringContaining("no longer exists"), "error"));
	});
});
