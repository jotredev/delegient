import { fireEvent, render as rtlRender, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useUiStore } from "../stores/ui-store";
import { TitlebarNav } from "./TitlebarNav";
import { TooltipProvider } from "./ui/tooltip";

function render(ui: ReactElement) {
	return rtlRender(<TooltipProvider>{ui}</TooltipProvider>);
}

const { history } = vi.hoisted(() => ({
	history: {
		back: vi.fn(),
		forward: vi.fn(),
		location: { state: { __TSR_index: 0 } },
		subscribe: vi.fn(() => () => undefined),
	},
}));

vi.mock("@tanstack/react-router", () => ({
	useCanGoBack: () => false,
	useNavigate: () => vi.fn(),
	useRouter: () => ({ history }),
}));

vi.mock("../lib/platform", () => ({
	isLinuxPlatform: () => false,
	isMacPlatform: () => true,
}));

describe("TitlebarNav", () => {
	beforeEach(() => {
		useUiStore.setState({ isSidebarOpen: true });
	});

	it.each([false, true])("keeps the same header row with sidebar open=%s", (open) => {
		useUiStore.setState({ isSidebarOpen: open });
		const { container, rerender } = render(<TitlebarNav />);
		const nav = container.querySelector('[data-slot="titlebar-nav"]');
		expect(nav).toHaveClass("top-0", "h-traffic-light-clearance", "left-titlebar-cluster-left");
		rerender(<TooltipProvider><TitlebarNav isFullScreen /></TooltipProvider>);
		expect(nav).toHaveClass("top-0", "h-toolbar", "left-titlebar-cluster-left-fullscreen");
		const brand = container.querySelector('[data-slot="titlebar-brand"]');
		expect(brand?.hasAttribute("aria-hidden")).toBe(!open);
		expect(screen.getByRole("button", { name: "Go back" })).toBeDisabled();
		expect(screen.getByRole("button", { name: "Go forward" })).toBeDisabled();
	});

	it("nudges the sidebar re-clamp when fullscreen or zoom moves the brand", () => {
		const onResize = vi.fn();
		window.addEventListener("resize", onResize);
		const { rerender } = render(<TitlebarNav />);
		expect(onResize).toHaveBeenCalledTimes(1);
		rerender(<TooltipProvider><TitlebarNav isFullScreen /></TooltipProvider>);
		expect(onResize).toHaveBeenCalledTimes(2);
		rerender(<TooltipProvider><TitlebarNav zoomFactor={1.25} /></TooltipProvider>);
		expect(onResize).toHaveBeenCalledTimes(3);
		// No brand to fit while the sidebar is closed.
		useUiStore.setState({ isSidebarOpen: false });
		rerender(<TooltipProvider><TitlebarNav isFullScreen zoomFactor={1.25} /></TooltipProvider>);
		expect(onResize).toHaveBeenCalledTimes(3);
		window.removeEventListener("resize", onResize);
	});

	it("fits the brand on fullscreen or zoom changes but not on every window resize", () => {
		const sidebar = document.createElement("div");
		sidebar.setAttribute("data-slot", "sidebar-container");
		document.body.appendChild(sidebar);
		const rect = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect");
		try {
			const { container, rerender } = render(<TitlebarNav />);
			const brand = container.querySelector<HTMLElement>('[data-slot="titlebar-brand"] span, [data-sidebar-brand]');
			expect(brand).not.toBeNull();
			const fits = () => rect.mock.contexts.filter((el) => el === brand).length;
			const initial = fits();
			expect(initial).toBeGreaterThan(0);
			for (let i = 0; i < 5; i++) window.dispatchEvent(new Event("resize"));
			expect(fits()).toBe(initial);
			rerender(<TooltipProvider><TitlebarNav isFullScreen /></TooltipProvider>);
			expect(fits()).toBeGreaterThan(initial);
		} finally {
			rect.mockRestore();
			sidebar.remove();
		}
	});

	it("exposes the sidebar's expanded state on the fixed toggle", () => {
		render(<TitlebarNav />);
		const toggle = screen.getByRole("button", { name: "Collapse sidebar" });
		expect(toggle).toHaveAttribute("aria-expanded", "true");
		fireEvent.click(toggle);
		expect(screen.getByRole("button", { name: "Expand sidebar" })).toBe(toggle);
		expect(toggle).toHaveAttribute("aria-expanded", "false");
	});

	it.each([false, true])("enables Settings Back without route history with sidebar open=%s", (open) => {
		useUiStore.setState({ isSidebarOpen: open });
		const onBack = vi.fn();
		history.back.mockClear();
		const { rerender } = render(<TitlebarNav historyLocked onBack={onBack} />);
		const back = screen.getByRole("button", { name: "Go back" });
		expect(back).toBeEnabled();
		fireEvent.click(back);
		expect(onBack).toHaveBeenCalledTimes(1);
		expect(history.back).not.toHaveBeenCalled();
		rerender(<TooltipProvider><TitlebarNav historyLocked /></TooltipProvider>);
		expect(back).toBeDisabled();
	});
});
