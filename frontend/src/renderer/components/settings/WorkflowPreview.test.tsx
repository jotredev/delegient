import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PreviewSettings } from "../../lib/workflow-preview";
import { installReactFlowDomMocks } from "../../test/react-flow-test-utils";
import { TooltipProvider } from "../ui/tooltip";
import { WorkflowPreview } from "./WorkflowPreview";

const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("motion/react", async (original) => ({ ...(await original<typeof import("motion/react")>()), useReducedMotion: () => motion.reduced }));

installReactFlowDomMocks();

const settings: PreviewSettings = { workers: 3, join: true, autoReview: true, rounds: 3, autoMerge: false };

function view(value: PreviewSettings) {
	const client = new QueryClient();
	const tree = (next: PreviewSettings) => (
		<QueryClientProvider client={client}>
			<TooltipProvider>
				<WorkflowPreview settings={next} />
			</TooltipProvider>
		</QueryClientProvider>
	);
	const rendered = render(tree(value));
	return { change: (next: PreviewSettings) => rendered.rerender(tree(next)) };
}

const current = () => document.querySelector('[aria-current="step"]')?.textContent ?? "";
const wait = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)));

beforeEach(() => {
	motion.reduced = false;
	vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

describe("workflow preview motion", () => {
	it("plays the steps on its own", async () => {
		view(settings);
		const first = current();
		await wait(5_000);
		expect(current()).not.toBe(first);
	});

	it("stands still with reduced motion and jumps only when a setting changes", async () => {
		motion.reduced = true;
		const preview = view(settings);
		const still = current();
		expect(still).not.toBe("");
		await wait(60_000);
		expect(current()).toBe(still);

		preview.change({ ...settings, autoMerge: true });
		const integrate = current();
		expect(integrate).not.toBe(still);
		await wait(60_000);
		expect(current()).toBe(integrate);
		expect(screen.getByTestId("workflow-preview")).toBeInTheDocument();
	});
});
