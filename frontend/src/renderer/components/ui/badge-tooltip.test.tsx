import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { appI18n } from "../../i18n";
import { apiClient } from "../../lib/api-client";
import { agentReadiness } from "../../test/agent-readiness-fixtures";
import { HarnessUpdateNotice } from "../HarnessUpdateNotice";
import { Badge } from "./badge";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "./tooltip";

afterEach(cleanup);

describe("Tooltip surface", () => {
	it("is inverted (foreground on background), without shadow, with an arrow in the same colour", () => {
		render(
			<TooltipProvider>
				<Tooltip open>
					<TooltipTrigger>trigger</TooltipTrigger>
					<TooltipContent>Hello tip</TooltipContent>
				</Tooltip>
			</TooltipProvider>,
		);
		const content = document.querySelector("[data-slot=tooltip-content]")!;
		expect(content).toHaveClass("bg-foreground", "text-background", "rounded-md");
		expect(content.className).not.toMatch(/shadow/);
		const arrow = content.querySelector("svg, span.rotate-45")!;
		expect(arrow.getAttribute("class")).toMatch(/fill-foreground|bg-foreground/);
		expect(arrow.getAttribute("class")).not.toMatch(/overlay/);
	});
});

describe("Badge variants", () => {
	it.each(["neutral", "outline", "accent", "success", "warning", "error"] as const)("%s carries no border colour", (variant) => {
		render(<Badge variant={variant}>x</Badge>);
		const cls = screen.getByText("x").className;
		expect(cls).not.toMatch(/\bborder-(?!transparent)\S+/);
	});

	it("uses tinted fills for outline, success and warning", () => {
		render(<><Badge variant="outline">o</Badge><Badge variant="success">s</Badge><Badge variant="warning">w</Badge></>);
		expect(screen.getByText("o")).toHaveClass("bg-foreground/8");
		expect(screen.getByText("s")).toHaveClass("bg-success/12", "text-success");
		expect(screen.getByText("w")).toHaveClass("bg-warning/12", "text-warning");
	});
});

describe("HarnessUpdateNotice card", () => {
	beforeEach(async () => {
		await appI18n.changeLanguage("en");
		localStorage.clear();
		const readiness = { agents: [agentReadiness("claude-code", "Claude Code")] };
		vi.spyOn(apiClient, "GET").mockImplementation(async (path) => {
			if (path === "/api/v1/agents/readiness") return { data: readiness } as never;
			if (path === "/api/v1/agents/installers") return { data: { agents: [{ agentId: "claude-code", methods: [{ id: "official-installer", available: true, updateAvailable: true }] }] } } as never;
			if (path === "/api/v1/agents/install-jobs") return { data: { jobs: [] } } as never;
			if (path === "/api/v1/agents/auth-plans") return { data: { plans: [{ agentId: "claude-code", action: "login", available: true }] } } as never;
			if (path === "/api/v1/agents/{agent}/update-advisory") return { data: { agentId: "claude-code", status: "behind_latest", currentVersion: "2.1.291", latestVersion: "2.1.292", maintenanceMethod: "official-installer", source: "official-release", checkedAt: "2026-10-07T00:00:00Z" } } as never;
			return { data: undefined } as never;
		});
		vi.spyOn(apiClient, "POST").mockResolvedValue({ data: readiness } as never);
	});
	afterEach(() => vi.restoreAllMocks());

	it("has no border or shadow and sits on the flyout surface", async () => {
		const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
		render(<QueryClientProvider client={client}><TooltipProvider><HarnessUpdateNotice enabled /></TooltipProvider></QueryClientProvider>);
		const card = await screen.findByRole("article", { name: /Claude Code/ });
		expect(card).toHaveClass("bg-(--flyout)", "rounded-(--radius-group)");
		expect(card.className).not.toMatch(/(^|\s)border\b|border-\(|shadow-/);
	});
});
