import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { GitHubRepoList, type SelectedRepo } from "./GitHubRepoList";
import { resetGitHubReposCacheForTests } from "./GitHubRepoPicker";

type Repo = { fullName: string; description: string; isPrivate: boolean; url: string; avatarUrl: string };

function repo(fullName: string): Repo {
	return {
		fullName,
		description: "",
		isPrivate: false,
		url: `https://github.com/${fullName}`,
		avatarUrl: `https://github.com/${fullName.split("/")[0]}.png?size=40`,
	};
}

const own = [repo("Acme/App"), repo("me/tool"), repo("other/lib")];
let listGitHubRepos: ReturnType<typeof vi.fn>;

function Harness({ clonedRepos = new Set<string>(), onChange }: { clonedRepos?: ReadonlySet<string>; onChange: (next: SelectedRepo[]) => void }) {
	const [selected, setSelected] = useState<SelectedRepo[]>([]);
	return (
		<GitHubRepoList
			selected={selected}
			clonedRepos={clonedRepos}
			onChange={(next) => {
				setSelected(next);
				onChange(next);
			}}
		/>
	);
}

describe("GitHubRepoList", () => {
	beforeEach(() => {
		resetGitHubReposCacheForTests();
		listGitHubRepos = vi.fn(async () => own);
		window.ao!.app.listGitHubRepos = listGitHubRepos as never;
	});

	it("shows an error with retry when listing fails", async () => {
		listGitHubRepos.mockRejectedValueOnce(new Error("gh failed"));
		render(<Harness onChange={vi.fn()} />);
		expect(await screen.findByText("Couldn't load your repositories.")).toBeInTheDocument();
		expect(screen.queryByText("No repositories found")).not.toBeInTheDocument();

		fireEvent.click(screen.getByRole("button", { name: "Retry" }));
		expect(await screen.findByText("Acme/App")).toBeInTheDocument();
		expect(screen.queryByText("Couldn't load your repositories.")).not.toBeInTheDocument();
	});

	it("says there are no repositories, not that loading failed, for an empty account", async () => {
		listGitHubRepos.mockResolvedValue([]);
		render(<Harness onChange={vi.fn()} />);
		expect(await screen.findByText("No repositories found")).toBeInTheDocument();
		expect(screen.queryByText("Couldn't load your repositories.")).not.toBeInTheDocument();
	});

	it("shows every repository of a large account", async () => {
		listGitHubRepos.mockResolvedValue(Array.from({ length: 120 }, (_, i) => repo(`big/repo-${i}`)));
		render(<Harness onChange={vi.fn()} />);
		expect(await screen.findByText("big/repo-119")).toBeInTheDocument();
		expect(screen.getAllByRole("checkbox")).toHaveLength(120);
	});

	it("checks several repositories", async () => {
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await screen.findByText("Acme/App");
		fireEvent.click(screen.getByRole("checkbox", { name: "Acme/App" }));
		fireEvent.click(screen.getByRole("checkbox", { name: "other/lib" }));
		expect(onChange).toHaveBeenLastCalledWith([
			{ url: "https://github.com/Acme/App", fullName: "Acme/App" },
			{ url: "https://github.com/other/lib", fullName: "other/lib" },
		]);
	});

	it("keeps the selection while searching", async () => {
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await screen.findByText("Acme/App");
		fireEvent.click(screen.getByRole("checkbox", { name: "Acme/App" }));
		fireEvent.change(screen.getByPlaceholderText("Search your repositories"), { target: { value: "tool" } });
		await waitFor(() => expect(screen.queryByRole("checkbox", { name: "other/lib" })).not.toBeInTheDocument());
		fireEvent.click(screen.getByRole("checkbox", { name: "me/tool" }));
		expect(onChange).toHaveBeenLastCalledWith([
			{ url: "https://github.com/Acme/App", fullName: "Acme/App" },
			{ url: "https://github.com/me/tool", fullName: "me/tool" },
		]);
	});

	it("marks repositories that are already projects", async () => {
		render(<Harness onChange={vi.fn()} clonedRepos={new Set(["acme/app"])} />);
		await screen.findByText("Acme/App");
		expect(screen.getByText("Already a project")).toBeInTheDocument();
		expect(screen.getByRole("checkbox", { name: "Acme/App" })).toBeDisabled();
		expect(screen.getByRole("checkbox", { name: "me/tool" })).toBeEnabled();
	});

	it("adds a pasted URL once", async () => {
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await screen.findByText("Acme/App");
		const input = screen.getByPlaceholderText("Or paste a repository URL");
		fireEvent.change(input, { target: { value: "https://gitlab.com/a/b.git" } });
		fireEvent.keyDown(input, { key: "Enter" });
		expect(onChange).toHaveBeenLastCalledWith([{ url: "https://gitlab.com/a/b.git", fullName: null }]);

		onChange.mockClear();
		fireEvent.change(input, { target: { value: "https://gitlab.com/a/b.git" } });
		fireEvent.keyDown(input, { key: "Enter" });
		expect(onChange).not.toHaveBeenCalled();
	});

	it("shows a pasted URL as a checked row that can be unchecked", async () => {
		const onChange = vi.fn();
		render(<Harness onChange={onChange} />);
		await screen.findByText("Acme/App");
		const input = screen.getByPlaceholderText("Or paste a repository URL");
		fireEvent.change(input, { target: { value: "https://gitlab.com/a/b.git" } });
		fireEvent.keyDown(input, { key: "Enter" });
		const box = screen.getByRole("checkbox", { name: "https://gitlab.com/a/b.git" });
		expect(box).toBeChecked();
		fireEvent.click(box);
		expect(onChange).toHaveBeenLastCalledWith([]);
		expect(screen.queryByRole("checkbox", { name: "https://gitlab.com/a/b.git" })).not.toBeInTheDocument();
	});

	it("keeps a checked repository visible after the search no longer lists it", async () => {
		render(<Harness onChange={vi.fn()} />);
		await screen.findByText("Acme/App");
		fireEvent.click(screen.getByRole("checkbox", { name: "Acme/App" }));
		fireEvent.change(screen.getByPlaceholderText("Search your repositories"), { target: { value: "tool" } });
		await waitFor(() => expect(screen.getAllByRole("checkbox")).toHaveLength(2));
		expect(screen.getByRole("checkbox", { name: "Acme/App" })).toBeChecked();
	});

	it("does not submit the form when Enter is pressed in the search field", async () => {
		render(<Harness onChange={vi.fn()} />);
		await screen.findByText("Acme/App");
		expect(fireEvent.keyDown(screen.getByPlaceholderText("Search your repositories"), { key: "Enter" })).toBe(false);
	});
});
