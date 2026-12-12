import { act, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useLiveNow } from "../../../hooks/useLiveClock";
import { LiveDuration } from "./LiveDuration";

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(new Date("2026-12-10T10:00:00Z"));
});
afterEach(() => vi.useRealTimers());

function Probe({ active }: { active: boolean }) {
	return <span>{useLiveNow(active)}</span>;
}

describe("LiveDuration", () => {
	it("counts up one second per second and shares the interval across clocks", () => {
		const { container } = render(
			<>
				<LiveDuration baseSeconds={43 * 60 + 2} deltaPerSecond={1} />
				<LiveDuration baseSeconds={7629} deltaPerSecond={1} />
			</>,
		);
		const text = () => Array.from(container.querySelectorAll("span")).map((node) => node.textContent);
		expect(text()).toEqual(["43m 02s", "2h 07m 09s"]);
		expect(vi.getTimerCount()).toBe(1);
		act(() => void vi.advanceTimersByTime(3000));
		expect(text()).toEqual(["43m 05s", "2h 07m 12s"]);
	});

	it("shows a still value and starts no timer at rate 0", () => {
		const { container } = render(<LiveDuration baseSeconds={90} deltaPerSecond={0} />);
		expect(container.textContent).toBe("1m 30s");
		expect(vi.getTimerCount()).toBe(0);
		act(() => void vi.advanceTimersByTime(5000));
		expect(container.textContent).toBe("1m 30s");
	});

	it("counts from the moment the snapshot was received, not from when it mounted", () => {
		const { container } = render(<LiveDuration baseSeconds={60} deltaPerSecond={1} since={Date.now() - 10_000} />);
		act(() => void vi.advanceTimersByTime(1000));
		expect(container.textContent).toBe("1m 11s");
	});

	it("stops the interval when the clocks unmount", () => {
		const { unmount } = render(<LiveDuration baseSeconds={0} deltaPerSecond={1} />);
		expect(vi.getTimerCount()).toBe(1);
		unmount();
		expect(vi.getTimerCount()).toBe(0);
	});

	it("an inactive hook subscribes to nothing", () => {
		render(<Probe active={false} />);
		expect(vi.getTimerCount()).toBe(0);
	});
});
