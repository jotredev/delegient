import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, it, vi } from "vitest";
import { ProjectPortSettings } from "./ProjectPortSettings";

const { getMock, putMock } = vi.hoisted(() => ({ getMock: vi.fn(), putMock: vi.fn() }));
vi.mock("../lib/api-client", () => ({ apiClient: { GET: getMock, PUT: putMock }, apiErrorMessage: () => "request failed" }));

let ports: unknown;
const project = { id: "p", name: "Example", config: { env: { A: "1" }, portOverrides: { API_PORT: "keep" } } };

beforeEach(() => {
	ports = {
		variables: [
			{ name: "API_PORT", moved: false, override: "keep" },
			{ name: "PORT", moved: true },
			{ name: "SHARED", moved: false, conflict: "values" },
		],
		skippedFiles: [{ path: "web/.env", reason: "not_a_file" }],
	};
	getMock.mockReset().mockImplementation(async (url: string) =>
		url.endsWith("port-variables") ? { data: ports } : { data: { status: "ok", project } },
	);
	putMock.mockReset().mockResolvedValue({ data: { status: "ok" } });
});

const renderSettings = () =>
	render(
		<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
			<ProjectPortSettings projectId="p" />
		</QueryClientProvider>,
	);

it("lists variables by name and corrects one without dropping other settings", async () => {
	renderSettings();
	expect(await screen.findByText("PORT")).toBeInTheDocument();
	expect(screen.getByText("web/.env")).toBeInTheDocument();
	expect(screen.queryByRole("combobox", { name: /SHARED/ })).not.toBeInTheDocument();
	await userEvent.click(screen.getByRole("combobox", { name: "Port of PORT" }));
	await userEvent.click(await screen.findByRole("option", { name: "Do not move" }));
	await waitFor(() => expect(putMock).toHaveBeenCalledOnce());
	expect(putMock.mock.calls[0][1].body).toEqual({
		displayName: "Example",
		config: { env: { A: "1" }, portOverrides: { API_PORT: "keep", PORT: "keep" } },
	});
});

it("says when there is nothing to correct", async () => {
	ports = { variables: [], skippedFiles: [] };
	renderSettings();
	expect(await screen.findByText("No variables with local ports.")).toBeInTheDocument();
});

it("shows why the list could not be read", async () => {
	getMock.mockResolvedValue({ error: { code: "INTERNAL", message: "boom" } });
	renderSettings();
	expect(await screen.findByRole("alert")).toBeInTheDocument();
});

it("shows the settings loading state until the list arrives", async () => {
	let arrive = () => {};
	getMock.mockImplementation(() => new Promise((resolve) => (arrive = () => resolve({ data: ports }))));
	renderSettings();
	const busy = screen.getByLabelText("Loading project settings…");
	expect(busy).toHaveAttribute("aria-busy", "true");
	expect(busy.querySelector(".settings-row-bar")).toBeEmptyDOMElement();
	arrive();
	expect(await screen.findByText("PORT")).toBeInTheDocument();
	expect(screen.queryByLabelText("Loading project settings…")).not.toBeInTheDocument();
});
