/**
 * DEV-only demo data for the workflow detail panels. Like `workflow-demo-fixture.ts` it is never
 * imported statically: `lib/workflow-panel-queries.ts` loads it behind the literal
 * `import.meta.env.DEV`, so production builds drop it. Typed against the generated schema.
 *
 * Worker ids follow the plan fixture: `worker-41` integrated, `worker-42` working (no PR),
 * `worker-43` fixing, `worker-44` not started.
 */
import type { components } from "../../api/schema";
import type { WorkspaceFilesResponse, WorkspaceFileSummary, WorkspaceHistoryResponse } from "../hooks/useSessionWorkspaceFiles";
import type { WorkflowDemoScenario } from "./workflow-demo-fixture";

type Schemas = components["schemas"];
export type DemoPr = Schemas["SessionPRSummary"];

/** Marker the production-purity test searches the built bundle for. */
export const WORKFLOW_DEMO_PANELS_MARKER = "__workflow_demo_panels__";

const PR_NUMBER: Record<number, number> = { 41: 56, 42: 57, 43: 58, 44: 59 };

function workerNumber(sessionId: string): number | null {
	const match = /^worker-(\d+)$/.exec(sessionId);
	return match ? Number(match[1]) : null;
}

/** Does this worker have a pull request in the scenario? Mirrors `workflowDemoPlan`. */
function hasPr(scenario: WorkflowDemoScenario, number: number): boolean {
	if (scenario === "done") return number in PR_NUMBER;
	if (scenario === "midflight") return number === 41 || number === 43;
	return false;
}

/** Reviewer comments on worker #43's PR: one on a changed line, one on a line the patch does not show. */
const DEMO_THREADS: NonNullable<DemoPr["threads"]> = [
	{
		comments: [{ author: "codex-reviewer", body: "This writes the session token to disk in plain text. Keep it in the system keychain instead.", id: "c-1", isBot: true }],
		id: "thread-1",
		line: 25,
		path: "backend/internal/auth/session_store.go",
		resolved: false,
	},
	{
		comments: [{ author: "codex-reviewer", body: "Add a refresh test with the clock moved forward.", id: "c-2", isBot: true }],
		id: "thread-2",
		line: 90,
		path: "backend/internal/auth/session_store.go",
		resolved: true,
	},
];

const REQUESTS: Record<number, string> = {
	41: "Implement the OAuth endpoints in the daemon.\n\nAdd /auth/google and /auth/github with PKCE, store the state in memory for 10 minutes and return a typed error when the provider rejects the code.",
	42: "Add the Google and GitHub login buttons to the sign in screen, with loading and error states.",
	43: "Keep the session alive: refresh the token five minutes before it expires and store it in the system keychain.",
	44: "Write the end to end tests for the whole login flow once the other three sub-issues are integrated.",
};

/** The first message the worker conversation received, as the history endpoint would give it. */
export function demoFirstRequest(scenario: WorkflowDemoScenario, sessionId: string, now: number): { text: string; at: string } | null {
	const number = workerNumber(sessionId);
	if (number === null || scenario === "created") return null;
	const text = REQUESTS[number];
	return text ? { text, at: new Date(now - 100 * 60_000).toISOString() } : null;
}

/** A merged pull request belongs to a worker that is done: its worktree has been cleaned up. */
function isMerged(scenario: WorkflowDemoScenario, number: number): boolean {
	return scenario === "done" || number === 41;
}

/** The worker's pull request, with the checks the CI runs on it. */
export function demoWorkerPrs(scenario: WorkflowDemoScenario, sessionId: string, now: number): DemoPr[] {
	const number = workerNumber(sessionId);
	if (number === null || !hasPr(scenario, number)) return [];
	const prNumber = PR_NUMBER[number] as number;
	const merged = isMerged(scenario, number);
	const url = `https://github.com/acme/app/pull/${prNumber}`;
	const names = ["backend-tests", "frontend-typecheck", "lint", "build"];
	return [
		{
			additions: 0,
			author: "demo",
			changedFiles: 0,
			ci: {
				autoInjectCI: false,
				checks: names.map((name) => ({ name, status: "passed" as const, url: `${url}/checks` })),
				failingChecks: [],
				state: "passing",
			},
			commitCount: workOf(scenario, sessionId).commits.length,
			commits: workOf(scenario, sessionId).commits.map((commit) => ({ author: "demo", committedAt: new Date(now - commit.minutesAgo * 60_000).toISOString(), headline: commit.subject, sha: commit.sha })),
			deletions: 0,
			headSha: "9b21d4e",
			htmlUrl: url,
			labels: [],
			mergeability: { prUrl: url, reasons: [], state: merged ? "unknown" : "mergeable" },
			number: prNumber,
			provider: "github",
			repo: "acme/app",
			requestedReviewers: [],
			review: { decision: merged ? "approved" : "changes_requested", hasUnresolvedHumanComments: false, unresolvedBy: [] },
			sourceBranch: `orchestrator/sub-${number}/root`,
			state: merged ? "merged" : "open",
			targetBranch: "feat/40-login-social",
			threads: number === 43 ? DEMO_THREADS : [],
			title: `Sub-issue #${number}`,
			updatedAt: new Date(now - 5 * 60_000).toISOString(),
			url,
		},
	];
}

// ---------------------------------------------------------------------------------------------
// Changes: commits, uncommitted work and one patch per file, as the workspace routes answer them.
// ---------------------------------------------------------------------------------------------

type FileSpec = { path: string; status: WorkspaceFileSummary["status"]; patch: string };
type CommitSpec = { sha: string; subject: string; minutesAgo: number; files: FileSpec[] };

const header = (path: string) => `diff --git a/${path} b/${path}\n--- a/${path}\n+++ b/${path}`;
const addedFile = (path: string, lines: string[]): FileSpec => ({
	path,
	status: "added",
	patch: `${header(path)}\n@@ -0,0 +1,${lines.length} @@\n${lines.map((line) => `+${line}`).join("\n")}`,
});
const deletedFile = (path: string, lines: string[]): FileSpec => ({
	path,
	status: "deleted",
	patch: `${header(path)}\n@@ -1,${lines.length} +0,0 @@\n${lines.map((line) => `-${line}`).join("\n")}`,
});
const modifiedFile = (path: string, start: number, section: string, before: string[], removed: string[], added: string[], after: string[]): FileSpec => ({
	path,
	status: "modified",
	patch: `${header(path)}\n@@ -${start},${before.length + removed.length + after.length} +${start},${before.length + added.length + after.length} @@ ${section}\n${[
		...before.map((line) => ` ${line}`),
		...removed.map((line) => `-${line}`),
		...added.map((line) => `+${line}`),
		...after.map((line) => ` ${line}`),
	].join("\n")}`,
});

const counts = (patch: string) => {
	const rows = patch.split("\n").filter((line) => !/^(diff --git|--- |\+\+\+ |@@)/.test(line));
	return { additions: rows.filter((line) => line.startsWith("+")).length, deletions: rows.filter((line) => line.startsWith("-")).length };
};
const summarize = (file: FileSpec): WorkspaceFileSummary & { editable: boolean; fileFingerprint: string } => ({ ...counts(file.patch), binary: false, editable: false, fileFingerprint: file.path, path: file.path, size: file.patch.length, status: file.status });

const REFRESH = addedFile("backend/internal/auth/refresh.go", [
	"package auth",
	"",
	"import \"time\"",
	"",
	"// refreshMargin is how long before expiry the token is renewed.",
	"const refreshMargin = 5 * time.Minute",
	"",
	"// NeedsRefresh reports whether the session expires within the margin.",
	"func NeedsRefresh(s Session, now time.Time) bool {",
	"\treturn s.ExpiresAt.Sub(now) <= refreshMargin",
	"}",
]);
const SESSION_STORE = modifiedFile(
	"backend/internal/auth/session_store.go",
	20,
	"func (s *Store) Save(ctx context.Context, sess Session) error {",
	["\tif sess.Token == \"\" {", "\t\treturn ErrEmptyToken", "\t}"],
	["\treturn s.db.Put(ctx, sess.ID, sess)"],
	[
		"\t// Keep the token next to the session so a refresh can read it back.",
		"\tpath := filepath.Join(s.dir, sess.ID+\".json\")",
		"\tdata, err := json.Marshal(sess)",
		"\tif err != nil {",
		"\t\treturn fmt.Errorf(\"encode session: %w\", err)",
		"\t}",
		"\treturn os.WriteFile(path, data, 0o600)",
	],
	["}"],
);
const AUTH_TS = modifiedFile(
	"frontend/src/renderer/lib/auth.ts",
	8,
	"export async function ensureSession(): Promise<Session> {",
	["\tconst session = await loadSession();"],
	["\treturn session;"],
	["\tif (needsRefresh(session, Date.now())) return refreshSession(session);", "\treturn session;"],
	["}"],
);
const OLD_TOKEN = deletedFile("backend/internal/auth/old_token.go", ["package auth", "", "// legacyToken is replaced by Session.Token.", "type legacyToken string"]);
const REFRESH_TEST = addedFile("backend/internal/auth/refresh_test.go", [
	"package auth",
	"",
	"func TestNeedsRefreshInsideMargin(t *testing.T) {",
	"\tnow := time.Now()",
	"\tif !NeedsRefresh(Session{ExpiresAt: now.Add(4 * time.Minute)}, now) {",
	"\t\tt.Fatal(\"expected a refresh\")",
	"\t}",
	"}",
]);

const WORK: Record<number, { commits: CommitSpec[]; uncommitted: FileSpec[] }> = {
	41: {
		commits: [
			{ sha: "9b21d4e7a3c05f1b8d2e6a94c70f3b15de8a2c61", subject: "Add OAuth start and callback endpoints", minutesAgo: 190, files: [addedFile("backend/internal/auth/oauth.go", ["package auth", "", "// StartURL builds the provider redirect for the given state.", "func StartURL(provider, state string) string {", "\treturn providers[provider].authorizeURL + \"?state=\" + state", "}"]), modifiedFile("backend/internal/httpd/controllers/auth.go", 12, "func (c *Controller) Routes() {", ["\tr := c.router"], [], ["\tr.Get(\"/auth/{provider}\", c.start)", "\tr.Get(\"/auth/{provider}/callback\", c.callback)"], ["}"])] },
			{ sha: "c3d5a10f94be27768a1d0e3c5b9f21a47d86e0b3", subject: "Map provider errors to typed errors", minutesAgo: 150, files: [addedFile("backend/internal/auth/oauth_test.go", ["package auth", "", "func TestProviderErrorMapsToTypedError(t *testing.T) {", "\t// the provider rejected the code", "}"])] },
		],
		uncommitted: [],
	},
	42: {
		commits: [{ sha: "41ab9f2c80d3e7b5a6914f0c2e8d7a3b95c1f604", subject: "Scaffold the sign in screen", minutesAgo: 70, files: [addedFile("frontend/src/renderer/components/SignIn.tsx", ["export function SignIn() {", "\treturn <div>Sign in</div>;", "}"])] }],
		uncommitted: [modifiedFile("frontend/src/renderer/components/SignIn.tsx", 1, "export function SignIn() {", [], ["\treturn <div>Sign in</div>;"], ["\tconst { t } = useTranslation();", "\treturn <Button>{t(\"auth.google\")}</Button>;"], ["}"])],
	},
	43: {
		commits: [
			{ sha: "a1f3c9e5d0b7482c6e19f3a8d5c0b2147e9a6f3d", subject: "Add the refresh margin and NeedsRefresh", minutesAgo: 95, files: [REFRESH] },
			{ sha: "c90a4f2b17e68d3a05c4b9e2f8d1a7630b5e9c14", subject: "Store the session on disk", minutesAgo: 60, files: [SESSION_STORE] },
			{ sha: "e4d2b8a61f3c97055a2d8e4b0c6f1937a8d5b2e0", subject: "Refresh the token before it expires", minutesAgo: 35, files: [AUTH_TS] },
		],
		uncommitted: [OLD_TOKEN, REFRESH_TEST],
	},
};

function workOf(scenario: WorkflowDemoScenario, sessionId: string): { commits: CommitSpec[]; uncommitted: FileSpec[] } {
	const number = workerNumber(sessionId);
	if (number === null || scenario === "created") return { commits: [], uncommitted: [] };
	return WORK[number] ?? { commits: [], uncommitted: [] };
}

/** What the workspace routes answer for a worker's worktree: its commits and the combined file manifest. */
export function demoChanges(scenario: WorkflowDemoScenario, sessionId: string, now: number): { history: WorkspaceHistoryResponse; manifest: WorkspaceFilesResponse } {
	const { commits, uncommitted } = workOf(scenario, sessionId);
	const byPath = new Map<string, WorkspaceFileSummary>();
	for (const file of [...commits.flatMap((commit) => commit.files), ...uncommitted]) {
		const previous = byPath.get(file.path);
		const next = summarize(file);
		byPath.set(file.path, previous ? { ...next, additions: previous.additions + next.additions, deletions: previous.deletions + next.deletions } : next);
	}
	const files = [...byPath.values()];
	const summary = { files: files.length, additions: files.reduce((sum, f) => sum + f.additions, 0), deletions: files.reduce((sum, f) => sum + f.deletions, 0) };
	const history: WorkspaceHistoryResponse = {
		commits: commits.map((commit) => ({ author: "demo", files: commit.files.map(summarize), sha: commit.sha, subject: commit.subject, timestamp: new Date(now - commit.minutesAgo * 60_000).toISOString() })).reverse(),
		sessionId,
		view: { baseRef: "feat/40-login-social", kind: "checked_out", rangeMode: "since_base" },
	};
	const manifest: WorkspaceFilesResponse = {
		commits: [],
		files,
		sections: { committed: [], staged: [], unstaged: [], untracked: [], uncommitted: uncommitted.map(summarize) },
		sessionId,
		summary,
		truncated: false,
	};
	return { history, manifest };
}

/**
 * Has the worker's worktree been removed? True for a finished worker (its pull request is merged),
 * so the Cambios tab shows the fallback that reads the changes from the pull request.
 */
export function demoWorkspaceGone(scenario: WorkflowDemoScenario, sessionId: string): boolean {
	const number = workerNumber(sessionId);
	return number !== null && hasPr(scenario, number) && isMerged(scenario, number);
}

/** The pull request's files and patches as GitHub reports them: only what the commits changed, never uncommitted work. */
export function demoPrFiles(scenario: WorkflowDemoScenario, sessionId: string): { files: Schemas["PRRemoteFile"][]; truncated: boolean } {
	const seen = new Map<string, FileSpec>();
	for (const file of workOf(scenario, sessionId).commits.flatMap((commit) => commit.files)) seen.set(file.path, file);
	const files = [...seen.values()].map((file) => ({ ...counts(file.patch), patch: file.patch, path: file.path, status: file.status as Schemas["PRRemoteFile"]["status"] }));
	return { files, truncated: false };
}

/** The patch of one file, as the diffs route answers for exactly one requested path. */
export function demoFileDiff(scenario: WorkflowDemoScenario, sessionId: string, path: string): { patch: string; deferred: string | null } {
	const { commits, uncommitted } = workOf(scenario, sessionId);
	const file = [...commits.flatMap((commit) => commit.files), ...uncommitted].find((candidate) => candidate.path === path);
	return { patch: file?.patch ?? "", deferred: null };
}
