import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import CloneRepositoryDialog, { joinCloneDestination, repositoryNameFromGitUrl, type CloneRepositoryDetails } from "./CloneRepositoryDialog";
import { resetGitHubReposCacheForTests } from "./GitHubRepoPicker";
import type { SelectedRepo } from "./GitHubRepoList";

const gitHub = vi.hoisted(() => ({
	requirements: [{ id: "gh", label: "gh", required: false, satisfied: true }] as Array<{ id: string; label: string; required: boolean; satisfied: boolean }>,
	auth: { isSuccess: true, isError: false, data: { satisfied: true } } as { isSuccess: boolean; isError: boolean; data?: { satisfied: boolean } },
}));
vi.mock("../hooks/useSystemRequirementsGate", async (importOriginal) => ({
	...(await importOriginal<typeof import("../hooks/useSystemRequirementsGate")>()),
	useSystemRequirementsGate: () => ({ query: { isSuccess: true, isError: false, refetch: vi.fn() }, requirements: gitHub.requirements }),
	useGitHubAuthRequirement: () => ({ ...gitHub.auth, refetch: vi.fn() }),
}));

function repo(fullName: string) {
	return {
		fullName,
		description: "",
		isPrivate: false,
		url: `https://github.com/${fullName}`,
		avatarUrl: `https://github.com/${fullName.split("/")[0]}.png?size=40`,
	};
}

type Props = React.ComponentProps<typeof CloneRepositoryDialog>;

function Harness(overrides: Partial<Props>) {
	const [value, setValue] = useState<CloneRepositoryDetails>({ remoteUrl: "", destinationParent: "~/delegient/projects" });
	return (
		<CloneRepositoryDialog
			disabled={false}
			error={null}
			onBack={vi.fn()}
			onChange={setValue}
			onClose={vi.fn()}
			onContinue={vi.fn()}
			onCheckDestination={async (input) => ({ remoteUrl: input.remoteUrl, path: joinCloneDestination(input.destinationParent, repositoryNameFromGitUrl(input.remoteUrl) ?? ""), exists: false, canUseExisting: false })}
			onUseExisting={vi.fn()}
			onCancel={vi.fn()}
			onContinueBatch={vi.fn()}
			open
			value={value}
			{...overrides}
		/>
	);
}

const acme: SelectedRepo = { url: "https://github.com/acme/app", fullName: "acme/app" };

describe("CloneRepositoryDialog repository list", () => {
	beforeEach(() => {
		resetGitHubReposCacheForTests();
		window.ao!.app.listGitHubRepos = vi.fn(async () => [repo("acme/app"), repo("acme/api")]) as never;
	});
	afterEach(() => {
		gitHub.requirements = [{ id: "gh", label: "gh", required: false, satisfied: true }];
		gitHub.auth = { isSuccess: true, isError: false, data: { satisfied: true } };
		window.localStorage.removeItem("ao.clone.lastDestinationParent");
	});

	it("shows the repository list when GitHub is ready", async () => {
		render(<Harness />);
		expect(await screen.findByText("acme/app")).toBeInTheDocument();
		expect(screen.getByText("acme/api")).toBeInTheDocument();
		expect(document.querySelector("#cloneRepositoryUrl")).toBeNull();
	});

	it("clones several repositories", async () => {
		const onContinueBatch = vi.fn();
		render(<Harness onContinueBatch={onContinueBatch} />);
		fireEvent.click(await screen.findByRole("checkbox", { name: "acme/app" }));
		fireEvent.click(screen.getByRole("checkbox", { name: "acme/api" }));
		const button = screen.getByRole("button", { name: "Clone 2 repositories" });
		expect(button).toBeEnabled();
		fireEvent.click(button);
		expect(onContinueBatch).toHaveBeenCalledWith(
			[{ url: "https://github.com/acme/app", fullName: "acme/app" }, { url: "https://github.com/acme/api", fullName: "acme/api" }],
			"~/delegient/projects",
		);
	});

	it("one repository uses the single flow", async () => {
		const onContinue = vi.fn();
		const onContinueBatch = vi.fn();
		render(<Harness onContinue={onContinue} onContinueBatch={onContinueBatch} />);
		fireEvent.click(await screen.findByRole("checkbox", { name: "acme/app" }));
		const button = screen.getByRole("button", { name: "Continue" });
		await waitFor(() => expect(button).toBeEnabled());
		fireEvent.click(button);
		expect(onContinue).toHaveBeenCalledWith(expect.objectContaining({
			remoteUrl: "https://github.com/acme/app",
			destinationParent: "~/delegient/projects",
			targetPath: "~/delegient/projects/app",
		}));
		expect(onContinueBatch).not.toHaveBeenCalled();
	});

	it("offers GitHub setup when gh is missing", async () => {
		gitHub.requirements = [{ id: "gh", label: "gh", required: false, satisfied: false }];
		const onContinue = vi.fn();
		render(<Harness onContinue={onContinue} />);
		expect(screen.getByRole("button", { name: "Set up GitHub" })).toBeInTheDocument();
		fireEvent.change(document.querySelector("#cloneRepositoryUrl")!, { target: { value: "https://github.com/acme/app" } });
		const button = screen.getByRole("button", { name: "Continue" });
		await waitFor(() => expect(button).toBeEnabled());
		fireEvent.click(button);
		expect(onContinue).toHaveBeenCalledWith(expect.objectContaining({ remoteUrl: "https://github.com/acme/app" }));
	});

	it("shows batch progress", () => {
		const onCancelBatch = vi.fn();
		render(<Harness batch={{ index: 2, total: 5, repo: acme }} activity="cloning" cloning onCancelBatch={onCancelBatch} />);
		expect(screen.getByText("Cloning 2 of 5: acme/app")).toBeInTheDocument();
		fireEvent.click(screen.getByRole("button", { name: "Cancel clone" }));
		expect(onCancelBatch).toHaveBeenCalledOnce();
	});

	it("shows the summary", () => {
		const onCloseSummary = vi.fn();
		render(<Harness
			batchOutcomes={[
				{ repo: acme, status: "created" },
				{ repo: { url: "https://github.com/acme/api", fullName: "acme/api" }, status: "needs_attention", path: "/x/api", message: "auth failed" },
			]}
			onCloseSummary={onCloseSummary}
		/>);
		expect(screen.getByText("acme/api")).toBeInTheDocument();
		expect(screen.getByText("auth failed")).toBeInTheDocument();
		expect(screen.getByText("Folder: /x/api")).toBeInTheDocument();
		expect(screen.getByText("acme/app")).toBeInTheDocument();
		fireEvent.click(screen.getByRole("button", { name: "Close" }));
		expect(onCloseSummary).toHaveBeenCalledOnce();
	});

	it("keeps the URL input for the remote host dialog", () => {
		render(<Harness remote />);
		expect(document.querySelector("#cloneRepositoryUrl")).not.toBeNull();
	});

	it("keeps the first run source picker", () => {
		render(<Harness firstRun />);
		fireEvent.click(screen.getByRole("button", { name: "Get started" }));
		expect(screen.getByRole("combobox")).toBeInTheDocument();
		expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
	});
});
