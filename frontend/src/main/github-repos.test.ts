import { describe, expect, it, vi } from "vitest";
import { listGitHubRepos } from "./github-repos";

const restRow = (i: number) => ({
	full_name: `acme/repo-${i}`,
	description: i % 2 ? null : `repo ${i}`,
	private: i % 3 === 0,
	html_url: `https://github.com/acme/repo-${i}`,
	url: `https://api.github.com/repos/acme/repo-${i}`,
	owner: { login: "acme" },
});

describe("listGitHubRepos", () => {
	it("lists every page of the account's repositories", async () => {
		const stdout = Array.from({ length: 150 }, (_, i) => JSON.stringify(restRow(i))).join("\n") + "\n";
		const run = vi.fn().mockResolvedValue(stdout);
		const repos = await listGitHubRepos("", run);
		expect(run).toHaveBeenCalledWith(["api", "--paginate", "user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member", "--jq", ".[]"]);
		expect(repos).toHaveLength(150);
		expect(repos[3]).toEqual({
			fullName: "acme/repo-3",
			description: "",
			isPrivate: true,
			url: "https://github.com/acme/repo-3",
			avatarUrl: "https://github.com/acme.png?size=40",
		});
	});

	it("searches GitHub when a query is given", async () => {
		const run = vi.fn().mockResolvedValue(JSON.stringify([
			{ fullName: "acme/tool", description: "A tool", isPrivate: false, url: "https://github.com/acme/tool", owner: { login: "acme" } },
		]));
		const repos = await listGitHubRepos("  acme  ", run);
		expect(run).toHaveBeenCalledWith(["search", "repos", "--limit", "30", "--json", "fullName,description,isPrivate,url,owner", "--", "acme"]);
		expect(repos).toEqual([{ fullName: "acme/tool", description: "A tool", isPrivate: false, url: "https://github.com/acme/tool", avatarUrl: "https://github.com/acme.png?size=40" }]);
	});

	it("cuts the query to 100 characters", async () => {
		const run = vi.fn().mockResolvedValue("[]");
		await listGitHubRepos("x".repeat(150), run);
		expect(run.mock.calls[0][0].at(-1)).toBe("x".repeat(100));
	});

	it("rejects when gh fails", async () => {
		const run = vi.fn().mockRejectedValue(new Error("gh: not logged in"));
		await expect(listGitHubRepos("", run)).rejects.toThrow("not logged in");
	});

	it("skips rows without a name or URL and blank lines", async () => {
		const stdout = [
			JSON.stringify(restRow(1)),
			"",
			JSON.stringify({ description: "no name", html_url: "https://github.com/x/y" }),
			JSON.stringify({ full_name: "x/nourl" }),
			"   ",
			JSON.stringify(restRow(2)),
		].join("\n");
		const repos = await listGitHubRepos("", vi.fn().mockResolvedValue(stdout));
		expect(repos.map((r) => r.fullName)).toEqual(["acme/repo-1", "acme/repo-2"]);
	});
});
