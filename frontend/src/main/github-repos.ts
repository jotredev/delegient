export type GitHubRepoSummary = { fullName: string; description: string; isPrivate: boolean; url: string; avatarUrl: string };

type GitHubRepoRow = { fullName?: string; full_name?: string; description?: string | null; isPrivate?: boolean; private?: boolean; url?: string; html_url?: string; owner?: { login?: string } };

// Repositories the signed-in `gh` account can access. An empty query lists
// everything it can reach (its own, collaborations and organization repos) by
// recent push, following every page; a query searches every repository the
// account is allowed to see. `gh repo list` is not used for the empty query: it
// only lists the signed-in user's own repositories. Rejects when `gh` fails.
export async function listGitHubRepos(query: string, run: (args: string[]) => Promise<string>): Promise<GitHubRepoSummary[]> {
	const term = query.trim().slice(0, 100);
	const stdout = await run(term
		// `--` keeps a query that starts with "-" (a GitHub exclusion qualifier) from being read as a gh flag.
		? ["search", "repos", "--limit", "30", "--json", "fullName,description,isPrivate,url,owner", "--", term]
		// `--jq '.[]'` makes --paginate print one compact JSON object per line.
		: ["api", "--paginate", "user/repos?per_page=100&sort=pushed&affiliation=owner,collaborator,organization_member", "--jq", ".[]"]);
	const rows: GitHubRepoRow[] = term
		? (JSON.parse(stdout) as GitHubRepoRow[])
		: stdout.split("\n").filter((line) => line.trim()).map((line) => JSON.parse(line) as GitHubRepoRow);
	return rows.flatMap((row) => {
		const fullName = row.fullName ?? row.full_name;
		// `gh api user/repos` rows set `url` to the REST API URL, which git cannot clone.
		const url = row.html_url ?? row.url;
		if (!fullName || !url) return [];
		return [{
			fullName,
			description: row.description ?? "",
			isPrivate: (row.isPrivate ?? row.private) === true,
			url,
			avatarUrl: `https://github.com/${encodeURIComponent(row.owner?.login ?? fullName.split("/")[0] ?? "")}.png?size=40`,
		}];
	});
}
