import type { SelectedRepo } from "../components/GitHubRepoList";
import { repositoryNameFromGitUrl } from "../components/CloneRepositoryDialog";

export type CloneBatchOutcome =
	| { repo: SelectedRepo; status: "created" }
	| { repo: SelectedRepo; status: "skipped"; reason: "same_folder" | "cancelled" }
	| { repo: SelectedRepo; status: "needs_attention"; path: string | null; message: string };

export type CloneBatchStepResult =
	| { status: "created" }
	| { status: "needs_attention"; path: string | null; message: string };

// Indexes of repos whose target folder name repeats an earlier repo's.
function conflictIndexes(repos: readonly SelectedRepo[]): Set<number> {
	const seen = new Set<string>();
	const conflicts = new Set<number>();
	repos.forEach((repo, index) => {
		const name = repositoryNameFromGitUrl(repo.url)?.toLowerCase();
		if (!name) return;
		if (seen.has(name)) conflicts.add(index);
		else seen.add(name);
	});
	return conflicts;
}

/** URLs whose target folder name repeats an earlier repo's (case-insensitive). */
export function sameFolderConflicts(repos: readonly SelectedRepo[]): Set<string> {
	return new Set([...conflictIndexes(repos)].map((index) => repos[index]!.url));
}

export async function runCloneBatch(
	repos: readonly SelectedRepo[],
	step: (repo: SelectedRepo, signal: AbortSignal) => Promise<CloneBatchStepResult>,
	options: { signal: AbortSignal; onProgress: (index: number, total: number, repo: SelectedRepo) => void },
): Promise<CloneBatchOutcome[]> {
	const conflicts = conflictIndexes(repos);
	const total = repos.length - conflicts.size;
	const outcomes: CloneBatchOutcome[] = [];
	let attempted = 0;
	for (const [index, repo] of repos.entries()) {
		if (conflicts.has(index)) {
			outcomes.push({ repo, status: "skipped", reason: "same_folder" });
			continue;
		}
		if (options.signal.aborted) {
			outcomes.push({ repo, status: "skipped", reason: "cancelled" });
			continue;
		}
		attempted += 1;
		options.onProgress(attempted, total, repo);
		try {
			const result = await step(repo, options.signal);
			outcomes.push({ repo, ...result });
		} catch (error) {
			outcomes.push({
				repo,
				status: "needs_attention",
				path: null,
				message: error instanceof Error ? error.message : String(error),
			});
		}
	}
	return outcomes;
}
