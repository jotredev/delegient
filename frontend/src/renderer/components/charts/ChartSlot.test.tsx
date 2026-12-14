import { render, screen } from "@testing-library/react";
import { Suspense, lazy } from "react";
import { describe, expect, it, vi } from "vitest";
import { ChartSlot } from "./ChartSlot";

vi.mock("../../lib/telemetry", () => ({ captureRendererException: vi.fn() }));

describe("ChartSlot", () => {
	it("shows the loading text at the chart's height while the chunk loads", () => {
		const Pending = lazy(() => new Promise<never>(() => undefined));
		const { container } = render(<ChartSlot errorLabel="Error" height={140} loadingLabel="Cargando"><Pending /></ChartSlot>);
		expect(screen.getByText("Cargando")).toBeTruthy();
		expect((container.querySelector("[data-chart-placeholder]") as HTMLElement).style.height).toBe("140px");
	});

	it("shows the error text when the chart fails, without throwing past the slot", () => {
		const spy = vi.spyOn(console, "error").mockImplementation(() => undefined);
		const Broken = () => {
			throw new Error("boom");
		};
		render(<ChartSlot errorLabel="No se pudo cargar" height={140} loadingLabel="Cargando"><Broken /></ChartSlot>);
		expect(screen.getByText("No se pudo cargar")).toBeTruthy();
		spy.mockRestore();
	});

	it("renders the chart once it has loaded", async () => {
		const Ready = lazy(() => Promise.resolve({ default: () => <p>listo</p> }));
		render(<ChartSlot errorLabel="Error" height={140} loadingLabel="Cargando"><Ready /></ChartSlot>);
		expect(await screen.findByText("listo")).toBeTruthy();
		void Suspense;
	});
});
