import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Settings } from "../../hooks/useSettings";
import { useUiStore } from "../../stores/ui-store";

const { settingsMock, updateRetentionMock, updateCommitAttributionMock, updateSkillSharingMock, skillSharingError } = vi.hoisted(() => ({
	updateSkillSharingMock: vi.fn(),
	skillSharingError: { current: undefined as string | undefined },
	settingsMock: vi.fn(),
	updateRetentionMock: vi.fn(),
	updateCommitAttributionMock: vi.fn(),
}));

const idle = { update: vi.fn(), saving: false, error: undefined };
vi.mock("../../hooks/useSettings", () => ({
	useSettings: () => ({ settings: settingsMock(), isLoading: false, error: null }),
	useUpdateSessionInterface: () => idle,
	useUpdateVersionRefresh: () => idle,
	useUpdateSessionRetention: () => ({ update: updateRetentionMock, saving: false, error: undefined }),
	useUpdateSkillSharing: () => ({ update: updateSkillSharingMock, saving: false, error: skillSharingError.current }),
	useUpdateCommitAttribution: () => ({ update: updateCommitAttributionMock, saving: false, error: undefined }),
}));

vi.mock("../../hooks/useEditorHandoff", () => ({
	useEditorPreference: () => ({ data: { editors: [] }, isPending: false, isError: false }),
	useSetPreferredEditor: () => ({ mutate: vi.fn(), isPending: false, isError: false }),
}));

// The real rows read the cloud gate and the CLI link; this file covers retention.
vi.mock("./DefaultCloudSandboxRow", () => ({ DefaultCloudSandboxSection: () => null }));
vi.mock("./DataRetentionSection", () => ({ DataRetentionSection: () => null }));
vi.mock("./CliLinkSettingsRow", () => ({ CliLinkSettings: () => null }));

import { GeneralSettingsSection } from "./GeneralSettingsSection";
import { TooltipProvider } from "../ui/tooltip";

function renderSection() {
	render(
		<QueryClientProvider client={new QueryClient()}>
			<TooltipProvider>
				<GeneralSettingsSection />
			</TooltipProvider>
		</QueryClientProvider>,
	);
}

function settings(overrides: Partial<Settings>): Settings {
	return {
		defaultSessionMode: "tui",
		harnessDefaults: {},
		chatHarnesses: [],
		client: "",
		localEnabled: true,
		cloudEnabled: false,
		cloudControlPlaneUrl: "",
		trackerIntakeEnabled: false,
		...overrides,
	};
}

beforeEach(() => {
	settingsMock.mockReset();
	updateRetentionMock.mockReset();
});

describe("color theme", () => {
	it("offers all three theme modes directly in Appearance", async () => {
		const user = userEvent.setup();
		settingsMock.mockReturnValue(settings({}));
		renderSection();
		expect(screen.queryByRole("button", { name: "Color theme" })).toBeNull();
		expect(screen.queryByText("Color theme")).toBeNull();
		const scope = within(screen.getByRole("heading", { name: "Appearance" }).closest("section")!);
		const theme = scope.getByRole("radiogroup", { name: "Theme" });
		expect(within(theme).getByRole("radio", { name: "Light" })).toBeInTheDocument();
		expect(within(theme).getByRole("radio", { name: "System" })).toBeInTheDocument();
		const previousTheme = useUiStore.getState().themePreference;
		try {
			await user.click(within(theme).getByRole("radio", { name: "Dark" }));
			expect(useUiStore.getState().themePreference).toBe("dark");
			expect(within(theme).getByRole("radio", { name: "Dark" })).toBeChecked();
			await user.keyboard("{ArrowLeft>}");
			await waitFor(() => expect(within(theme).getByRole("radio", { name: "Light" })).toBeChecked());
			await user.keyboard("{/ArrowLeft}");
		} finally {
			useUiStore.getState().setThemePreference(previousTheme);
		}
	});
});

it("places the file-opening preference, split panes and terminal controls in their own sections", async () => {
	settingsMock.mockReturnValue(settings({}));
	const previousDeveloperMode = useUiStore.getState().developerMode;
	useUiStore.getState().setDeveloperMode(false);
	try {
		renderSection();
		const workspace = within(screen.getByRole("heading", { name: "Workspace" }).closest("section")!);
		const terminal = within(screen.getByRole("heading", { name: "Terminal" }).closest("section")!);
		expect(workspace.getByRole("switch", { name: "Ask how to open chat files" })).toBeInTheDocument();
		expect(terminal.getByRole("switch", { name: /copy on select/i })).toBeInTheDocument();
		expect(workspace.queryByRole("switch", { name: "Split panes" })).not.toBeInTheDocument();
		await userEvent.click(screen.getByRole("switch", { name: "Developer mode" }));
		expect(workspace.getByRole("switch", { name: "Split panes" })).toBeInTheDocument();
	} finally {
		useUiStore.getState().setDeveloperMode(previousDeveloperMode);
	}
});

it("saves the file-opening preference from General settings", async () => {
	settingsMock.mockReturnValue(settings({}));
	renderSection();

	const setting = screen.getByRole("switch", { name: "Ask how to open chat files" });
	expect(setting).not.toBeChecked();
	await userEvent.click(setting);
	expect(setting).toBeChecked();
	expect(localStorage.getItem("ao.showFileOpenMenu")).toBe("true");
	await userEvent.click(setting);
	expect(setting).not.toBeChecked();
	expect(localStorage.getItem("ao.showFileOpenMenu")).toBe("false");
	localStorage.removeItem("ao.showFileOpenMenu");
});

describe("archived session retention", () => {
	it("saves the chosen number of days", async () => {
		settingsMock.mockReturnValue(settings({ sessionRetentionDays: 0 }));
		renderSection();

		const menu = screen.getByRole("button", { name: "Delete archived sessions" });
		expect(menu).toHaveTextContent("Never");
		await userEvent.click(menu);
		await userEvent.click(await screen.findByRole("menuitem", { name: "After 30 days" }));

		expect(updateRetentionMock).toHaveBeenCalledWith(30);
	});

	it("shows a value set outside the menu as itself", () => {
		settingsMock.mockReturnValue(settings({ sessionRetentionDays: 14 }));
		renderSection();

		expect(screen.getByRole("button", { name: "Delete archived sessions" })).toHaveTextContent("After 14 days");
	});

	it("hides the control on a daemon that cannot apply it", () => {
		settingsMock.mockReturnValue(settings({}));
		renderSection();

		expect(screen.queryByRole("button", { name: "Delete archived sessions" })).not.toBeInTheDocument();
	});
});

describe("Delegient attribution beta switch", () => {
	it("only appears in Developer Mode", () => {
		settingsMock.mockReturnValue(settings({}));
		useUiStore.setState({ developerMode: false });
		renderSection();
		expect(screen.queryByRole("switch", { name: "Delegient attribution (beta)" })).not.toBeInTheDocument();
	});

	it("reflects the daemon setting and saves a change to it", async () => {
		updateCommitAttributionMock.mockReset();
		settingsMock.mockReturnValue(settings({ commitAttribution: false }));
		useUiStore.setState({ developerMode: true });
		renderSection();
		const toggle = screen.getByRole("switch", { name: "Delegient attribution (beta)" });
		expect(toggle).not.toBeChecked();
		await userEvent.click(toggle);
		expect(updateCommitAttributionMock).toHaveBeenCalledWith(true);
	});
});

describe("Share skills between agents switch", () => {
	const name = "Share skills between agents";

	it("is hidden on a daemon that predates the setting", () => {
		settingsMock.mockReturnValue(settings({}));
		renderSection();
		expect(screen.queryByRole("switch", { name })).not.toBeInTheDocument();
	});

	it("reflects the daemon setting and saves a change to it", async () => {
		updateSkillSharingMock.mockReset();
		settingsMock.mockReturnValue(settings({ skillSharing: false }));
		useUiStore.setState({ developerMode: false });
		renderSection();
		const toggle = screen.getByRole("switch", { name });
		expect(toggle).not.toBeChecked();
		await userEvent.click(toggle);
		expect(updateSkillSharingMock).toHaveBeenCalledWith(true);
	});

	it("says when the change could not be saved", () => {
		settingsMock.mockReturnValue(settings({ skillSharing: true }));
		skillSharingError.current = "daemon unavailable";
		renderSection();
		expect(screen.getByRole("switch", { name })).toBeChecked();
		expect(screen.getByRole("alert")).toHaveTextContent("Couldn't save. Try again.");
		skillSharingError.current = undefined;
	});
});
