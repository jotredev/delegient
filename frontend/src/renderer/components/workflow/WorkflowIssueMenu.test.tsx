import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { openExternal } = vi.hoisted(() => ({ openExternal: vi.fn() }));
vi.mock("../../lib/bridge", () => ({ aoBridge: { app: { openExternal } } }));

import { TooltipProvider } from "../ui/tooltip";
import { WorkflowIssueMenu } from "./WorkflowIssueMenu";

const URL = "https://github.com/acme/app/issues/40";

function setup(props: Partial<Parameters<typeof WorkflowIssueMenu>[0]> = {}) {
	const onGoToChat = vi.fn();
	const onViewRequest = vi.fn();
	const onCardClick = vi.fn();
	const view = render(
		<TooltipProvider>
			<div onClick={onCardClick}>
				<WorkflowIssueMenu issueUrl={URL} onGoToChat={onGoToChat} onViewRequest={onViewRequest} {...props} />
			</div>
		</TooltipProvider>,
	);
	return { ...view, onGoToChat, onViewRequest, onCardClick };
}

beforeEach(() => {
	openExternal.mockReset().mockResolvedValue(undefined);
});

describe("WorkflowIssueMenu", () => {
	it("the trigger has an accessible name", () => {
		setup();
		expect(screen.getByRole("button", { name: "More actions" })).toBeInTheDocument();
	});

	it("opens with the three items", async () => {
		setup();
		await userEvent.click(screen.getByRole("button", { name: "More actions" }));
		expect(await screen.findByRole("menuitem", { name: "Go to the orchestrator chat" })).toBeInTheDocument();
		expect(screen.getByRole("menuitem", { name: "View what you asked" })).toBeInTheDocument();
		expect(screen.getByRole("menuitem", { name: "Open the issue on GitHub" })).toBeInTheDocument();
	});

	it("go to chat calls onGoToChat", async () => {
		const { onGoToChat } = setup();
		await userEvent.click(screen.getByRole("button", { name: "More actions" }));
		await userEvent.click(await screen.findByRole("menuitem", { name: "Go to the orchestrator chat" }));
		expect(onGoToChat).toHaveBeenCalledTimes(1);
	});

	it("view request calls onViewRequest", async () => {
		const { onViewRequest } = setup();
		await userEvent.click(screen.getByRole("button", { name: "More actions" }));
		await userEvent.click(await screen.findByRole("menuitem", { name: "View what you asked" }));
		expect(onViewRequest).toHaveBeenCalledTimes(1);
	});

	it("open issue opens the issue url externally", async () => {
		setup();
		await userEvent.click(screen.getByRole("button", { name: "More actions" }));
		await userEvent.click(await screen.findByRole("menuitem", { name: "Open the issue on GitHub" }));
		expect(openExternal).toHaveBeenCalledWith(URL);
	});

	it("open issue is disabled without a url", async () => {
		setup({ issueUrl: "" });
		await userEvent.click(screen.getByRole("button", { name: "More actions" }));
		const item = await screen.findByRole("menuitem", { name: "Open the issue on GitHub" });
		expect(item).toHaveAttribute("aria-disabled", "true");
		await userEvent.click(item);
		expect(openExternal).not.toHaveBeenCalled();
	});

	it("is keyboard operable and Escape closes it", async () => {
		const { onGoToChat } = setup();
		const trigger = screen.getByRole("button", { name: "More actions" });
		trigger.focus();
		await userEvent.keyboard("{Enter}");
		expect(await screen.findByRole("menu")).toBeInTheDocument();
		await userEvent.keyboard("{Escape}");
		expect(screen.queryByRole("menu")).toBeNull();
		trigger.focus();
		await userEvent.keyboard("{Enter}");
		await screen.findByRole("menu");
		await userEvent.keyboard("{Enter}");
		expect(onGoToChat).toHaveBeenCalledTimes(1);
	});

	it("opening the menu does not select the card", async () => {
		const { onCardClick } = setup();
		fireEvent.click(screen.getByRole("button", { name: "More actions" }));
		expect(onCardClick).not.toHaveBeenCalled();
	});
});
