import { act, render, screen, waitFor, within } from "@testing-library/react";
import { AnimatePresence } from "motion/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DaemonStartupLoader } from "./DaemonStartupLoader";

const gate = vi.hoisted(() => ({
	state: "checking" as "checking" | "ready" | "blocked",
	refetch: vi.fn(),
	reducedMotion: true,
}));

vi.mock("motion/react", async (importOriginal) => ({
	...(await importOriginal<typeof import("motion/react")>()),
	useReducedMotion: () => gate.reducedMotion,
}));
vi.mock("../hooks/useCommandPaletteEnabled", () => ({ useAppVersion: () => "0.15.3" }));
vi.mock("./InstallDependencyDialog", () => ({
	InstallDependencyDialog: () => <div role="dialog">Missing dependency</div>,
}));
vi.mock("../hooks/useSystemRequirementsGate", () => ({
	useSystemRequirementsGate: () => ({
		query: { isSuccess: gate.state !== "checking", refetch: gate.refetch },
		requirements: [],
		requirementsBlocked: gate.state === "blocked",
		ready: gate.state === "ready",
		probeFailed: false,
	}),
}));

describe("DaemonStartupLoader", () => {
	beforeEach(() => { gate.state = "checking"; gate.reducedMotion = true; });

	it("reports progress only as the service, tool check and workspace become ready", () => {
		const view = render(<DaemonStartupLoader serviceReady={false} workspaceReady={false} />);
		expect(screen.getByRole("status", { name: "Delegient is starting" })).toHaveAttribute("aria-busy", "true");
		expect(screen.getByText("0.15.3")).toBeInTheDocument();
		const progress = screen.getByRole("progressbar");
		expect(progress).toHaveAttribute("aria-valuenow", "0");

		view.rerender(<DaemonStartupLoader serviceReady workspaceReady={false} />);
		expect(progress).toHaveAttribute("aria-valuenow", "38");

		view.rerender(<DaemonStartupLoader serviceReady workspaceReady />);
		expect(progress).toHaveAttribute("aria-valuenow", "38");

		gate.state = "ready";
		view.rerender(<DaemonStartupLoader serviceReady workspaceReady={false} />);
		expect(progress).toHaveAttribute("aria-valuenow", "76");

		view.rerender(<DaemonStartupLoader serviceReady workspaceReady />);
		expect(progress).toHaveAttribute("aria-valuenow", "100");
	});

	it("keeps the dependency dialog and leaves the agent step incomplete while blocked", () => {
		gate.state = "blocked";
		render(<DaemonStartupLoader />);

		expect(screen.getByRole("dialog")).toHaveTextContent("Missing dependency");
		expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "38");
		const steps = screen.getByRole("list");
		expect(within(steps).getByText("Coding agents").closest("li")).toHaveAttribute("data-state", "blocked");
	});

	it("covers the viewport when mounted inside the board panel", () => {
		render(<main><DaemonStartupLoader /></main>);

		expect(screen.getByTestId("daemon-startup-loader").parentElement).toBe(document.body);
	});

	it("removes the curtain when there is no exit animation to play", async () => {
		const view = render(<AnimatePresence><DaemonStartupLoader key="startup" /></AnimatePresence>);

		view.rerender(<AnimatePresence />);

		await waitFor(() => expect(screen.queryByTestId("daemon-startup-loader")).not.toBeInTheDocument());
	});

	it("holds each visible milestone when the last two checks finish together", async () => {
		vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] });
		gate.reducedMotion = false;
		try {
			const view = render(<AnimatePresence custom={false}><DaemonStartupLoader key="startup" workspaceReady /></AnimatePresence>);
			const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });
			await advance(0);
			const progress = screen.getByRole("progressbar");
			expect(progress).toHaveAttribute("aria-valuenow", "38");

			gate.state = "ready";
			view.rerender(<AnimatePresence custom />);
			await advance(649);
			expect(progress).toHaveAttribute("aria-valuenow", "38");
			await advance(1);
			expect(progress).toHaveAttribute("aria-valuenow", "76");
			await advance(649);
			expect(progress).toHaveAttribute("aria-valuenow", "76");
			await advance(1);
			expect(progress).toHaveAttribute("aria-valuenow", "100");
			await advance(499);
			expect(progress).toBeVisible();
			await advance(1);
			expect(progress).not.toBeInTheDocument();
		} finally {
			vi.useRealTimers();
		}
	});
});
