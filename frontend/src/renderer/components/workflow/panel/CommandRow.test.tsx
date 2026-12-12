import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import type { ToolCall } from "../../../lib/workflow-panel-model";
import { TooltipProvider } from "../../ui/tooltip";
import { CommandRow } from "./CommandRow";

const call = (over: Partial<ToolCall> = {}): ToolCall => ({
	category: "test",
	command: "go test ./internal/auth/...",
	durationMs: 3100,
	endedAt: "2026-12-09T12:00:03Z",
	exitCode: 1,
	failed: true,
	id: "c1",
	kind: "command",
	mcpServer: "",
	name: "Bash",
	output: "FAIL delegient/internal/auth",
	outputTruncated: false,
	startedAt: "2026-12-09T12:00:00Z",
	summary: "",
	...over,
});

const show = (c: ToolCall, state: Parameters<typeof CommandRow>[0]["state"], serverRunning = false) =>
	render(<TooltipProvider><CommandRow call={c} serverRunning={serverRunning} state={state} /></TooltipProvider>);

describe("CommandRow", () => {
	it("says in words how it ended, with the exit code the agent reported", () => {
		show(call(), "failed");
		expect(screen.getByText("Failed · exit 1")).toBeInTheDocument();
		expect(screen.getByTestId("command-row")).toHaveTextContent(/· 3\.1s/);
		expect(screen.queryByText("Tests")).not.toBeInTheDocument();
	});

	it("drops the exit code when the agent did not report one", () => {
		show(call({ exitCode: null, failed: false }), "ok");
		expect(screen.getByText("Passed")).toBeInTheDocument();
	});

	it("shows running, server and no-result states by name", () => {
		const { rerender } = show(call({ endedAt: null, durationMs: null }), "running");
		expect(screen.getByText("Running")).toBeInTheDocument();
		rerender(<TooltipProvider><CommandRow call={call({ endedAt: null, durationMs: null })} state="server" /></TooltipProvider>);
		expect(screen.getByText("Server · off")).toBeInTheDocument();
		rerender(<TooltipProvider><CommandRow call={call({ endedAt: null, durationMs: null })} serverRunning state="server" /></TooltipProvider>);
		expect(screen.getByText("Server on")).toBeInTheDocument();
		rerender(<TooltipProvider><CommandRow call={call({ endedAt: null, durationMs: null })} state="unknown" /></TooltipProvider>);
		expect(screen.getByText("No result")).toBeInTheDocument();
	});

	it("prefers the agent's own summary, then the known-family line, then nothing", () => {
		const { rerender } = show(call({ summary: "Two tests fail, as expected." }), "failed");
		expect(screen.getByTestId("command-what")).toHaveTextContent("Two tests fail, as expected.");
		rerender(<TooltipProvider><CommandRow call={call()} state="failed" /></TooltipProvider>);
		expect(screen.getByTestId("command-what")).toHaveTextContent("Runs the Go tests");
		rerender(<TooltipProvider><CommandRow call={call({ command: "rm -rf build" })} state="ok" /></TooltipProvider>);
		expect(screen.queryByTestId("command-what")).not.toBeInTheDocument();
	});

	it("keeps the copy button inside the command block and the output in the mockup's frame", async () => {
		const user = userEvent.setup();
		show(call(), "failed");
		const copy = screen.getByRole("button", { name: "Copy the command" });
		expect(copy.closest("div")).toContainElement(screen.getByText("go test ./internal/auth/...", { exact: false }));
		await user.click(screen.getByRole("button", { name: "Show the output" }));
		expect(screen.getByText("FAIL delegient/internal/auth").tagName).toBe("PRE");
	});

	it("keeps the output behind a disclosure, says when it is truncated or empty, and copies the command", async () => {
		const user = userEvent.setup();
		const { rerender } = show(call({ outputTruncated: true }), "failed");
		expect(screen.queryByText("FAIL delegient/internal/auth")).not.toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Show the output" }));
		expect(screen.getByText("FAIL delegient/internal/auth")).toBeInTheDocument();
		expect(screen.getByText("The output is truncated.")).toBeInTheDocument();
		await user.click(screen.getByRole("button", { name: "Copy the command" }));
		expect(await navigator.clipboard.readText()).toBe("go test ./internal/auth/...");
		rerender(<TooltipProvider><CommandRow call={call({ output: "" })} state="ok" /></TooltipProvider>);
		expect(within(screen.getByTestId("command-row")).getByText("No output was kept.")).toBeInTheDocument();
	});
});
