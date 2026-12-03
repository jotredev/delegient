import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { LocalStartupCurtain, StartupCurtainHost, useStartupReadiness } from "./components/StartupCurtain";

const startup = vi.hoisted(() => ({ connected: false, route: "/_shell/", requirementsReady: false, routeFailed: false }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-router")>()),
	useRouterState: ({ select }: { select: (state: { matches: object[] }) => unknown }) =>
		select({ matches: [{ routeId: startup.route, status: startup.routeFailed ? "error" : "success" }] }),
}));

vi.mock("./components/DaemonStartupLoader", () => ({
	DaemonStartupLoader: ({ serviceReady, workspaceReady }: { serviceReady: boolean; workspaceReady: boolean }) => (
		<div data-service-ready={serviceReady} data-workspace-ready={workspaceReady}>startup screen</div>
	),
}));

vi.mock("./hooks/useSystemRequirementsGate", () => ({
	useSystemRequirementsGate: () => ({ blocked: !startup.requirementsReady, ready: startup.requirementsReady }),
}));

vi.mock("./lib/api-client", async (importOriginal) => ({
	...(await importOriginal<typeof import("./lib/api-client")>()),
	hasTrustedApiBaseUrl: () => startup.connected,
}));

function Shell({ loading }: { loading: boolean }) {
	useStartupReadiness({ serviceReady: true, workspaceReady: !loading, loading, failed: false });
	return <LocalStartupCurtain show />;
}

describe("StartupCurtainHost", () => {
	beforeEach(() => {
		startup.connected = false;
		startup.route = "/_shell/";
		startup.requirementsReady = false;
		startup.routeFailed = false;
	});

	it("keeps the same curtain when the router resolves, then reveals the app after its checks", async () => {
		const view = render(<StartupCurtainHost><p>Initial route</p></StartupCurtainHost>);
		const curtain = screen.getByText("startup screen");
		expect(curtain).toHaveAttribute("data-service-ready", "false");

		startup.connected = true;
		view.rerender(<StartupCurtainHost><Shell loading /></StartupCurtainHost>);
		expect(screen.getByText("startup screen")).toBe(curtain);
		expect(curtain).toHaveAttribute("data-service-ready", "true");

		view.rerender(<StartupCurtainHost><Shell loading={false} /></StartupCurtainHost>);
		expect(screen.getByText("startup screen")).toBe(curtain);
		expect(curtain).toHaveAttribute("data-workspace-ready", "true");

		startup.requirementsReady = true;
		view.rerender(<StartupCurtainHost><Shell loading={false} /></StartupCurtainHost>);
		await waitFor(() => expect(curtain).not.toBeInTheDocument());
	});

	it("allows the router to show an initial failure", () => {
		startup.routeFailed = true;
		render(<StartupCurtainHost><p>Could not load the workspace</p></StartupCurtainHost>);
		expect(screen.queryByText("startup screen")).not.toBeInTheDocument();
		expect(screen.getByText("Could not load the workspace")).toBeInTheDocument();
	});

	it("lets a remote project open while local requirements are still being checked", async () => {
		startup.route = "/_shell/host/$hostId/project/$projectId";
		render(<StartupCurtainHost><Shell loading={false} /></StartupCurtainHost>);
		await waitFor(() => expect(screen.queryByText("startup screen")).not.toBeInTheDocument());
	});
});
