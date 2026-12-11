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
import { segmentClass } from "../lib/workflow-time-model";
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
		comments: [{ author: "codex-reviewer", body: "Esto escribe el token de la sesión en disco en texto plano. Guárdalo en el llavero del sistema.", id: "c-1", isBot: true }],
		id: "thread-1",
		line: 25,
		path: "backend/internal/auth/session_store.go",
		resolved: false,
	},
	{
		comments: [{ author: "codex-reviewer", body: "Añade un test de renovación con el reloj adelantado.", id: "c-2", isBot: true }],
		id: "thread-2",
		line: 90,
		path: "backend/internal/auth/session_store.go",
		resolved: true,
	},
];

const REQUESTS: Record<number, string> = {
	41: "Crear los endpoints que inician el inicio de sesión con Google y GitHub y reciben la vuelta del proveedor.\n\nAñade /auth/google y /auth/github con PKCE, guarda el estado en memoria 10 minutos y devuelve un error tipado cuando el proveedor rechace el código.",
	42: "Añadir los botones de Google y GitHub a la pantalla de inicio de sesión, con estados de carga y de error.",
	43: "Mantener la sesión viva: renovar el token cinco minutos antes de que caduque y guardarlo en el llavero del sistema.",
	44: "Escribir los tests de extremo a extremo de todo el flujo de inicio de sesión cuando los otros tres sub-issues estén integrados.",
};

/** The first message the worker conversation received, as the history endpoint would give it. */
export function demoFirstRequest(scenario: WorkflowDemoScenario, sessionId: string, now: number): { text: string; at: string } | null {
	const number = workerNumber(sessionId);
	if (number === null) return scenario === "created" ? null : { text: PERSON_REQUESTS[0] as string, at: new Date(now - 212 * 60_000).toISOString() };
	if (scenario === "created") return null;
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
			{ sha: "9b21d4e7a3c05f1b8d2e6a94c70f3b15de8a2c61", subject: "Añadir los endpoints de inicio y vuelta de OAuth", minutesAgo: 190, files: [addedFile("backend/internal/auth/oauth.go", ["package auth", "", "// StartURL builds the provider redirect for the given state.", "func StartURL(provider, state string) string {", "\treturn providers[provider].authorizeURL + \"?state=\" + state", "}"]), modifiedFile("backend/internal/httpd/controllers/auth.go", 12, "func (c *Controller) Routes() {", ["\tr := c.router"], [], ["\tr.Get(\"/auth/{provider}\", c.start)", "\tr.Get(\"/auth/{provider}/callback\", c.callback)"], ["}"])] },
			{ sha: "c3d5a10f94be27768a1d0e3c5b9f21a47d86e0b3", subject: "Traducir los errores del proveedor a errores tipados", minutesAgo: 150, files: [addedFile("backend/internal/auth/oauth_test.go", ["package auth", "", "func TestProviderErrorMapsToTypedError(t *testing.T) {", "\t// the provider rejected the code", "}"])] },
		],
		uncommitted: [],
	},
	42: {
		commits: [{ sha: "41ab9f2c80d3e7b5a6914f0c2e8d7a3b95c1f604", subject: "Esqueleto de la pantalla de inicio de sesión", minutesAgo: 70, files: [addedFile("frontend/src/renderer/components/SignIn.tsx", ["export function SignIn() {", "\treturn <div>Sign in</div>;", "}"])] }],
		uncommitted: [modifiedFile("frontend/src/renderer/components/SignIn.tsx", 1, "export function SignIn() {", [], ["\treturn <div>Sign in</div>;"], ["\tconst { t } = useTranslation();", "\treturn <Button>{t(\"auth.google\")}</Button>;"], ["}"])],
	},
	43: {
		commits: [
			{ sha: "a1f3c9e5d0b7482c6e19f3a8d5c0b2147e9a6f3d", subject: "Añadir el margen de renovación y NeedsRefresh", minutesAgo: 95, files: [REFRESH] },
			{ sha: "c90a4f2b17e68d3a05c4b9e2f8d1a7630b5e9c14", subject: "Guardar la sesión en disco", minutesAgo: 60, files: [SESSION_STORE] },
			{ sha: "e4d2b8a61f3c97055a2d8e4b0c6f1937a8d5b2e0", subject: "Renovar el token antes de que caduque", minutesAgo: 35, files: [AUTH_TS] },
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

// ---------------------------------------------------------------------------------------------
// Instrucciones, Actividad and Historial: what each demo worker was told and did, as the daemon's
// delivered-prompts, tool-calls, servers and events routes would answer, plus the time segments.
// ---------------------------------------------------------------------------------------------

type ToolCall = Schemas["ToolCallResponse"];
type SessionEvent = Schemas["SessionEventResponse"];
type Prompt = Schemas["DeliveredPromptResponse"];
type Server = Schemas["SessionServerResponse"];

const at = (now: number, minutesAgo: number) => new Date(now - minutesAgo * 60_000).toISOString();

type CallSpec = {
	kind: ToolCall["kind"];
	minutesAgo: number;
	name?: string;
	mcpServer?: string;
	command?: string;
	summary?: string;
	seconds?: number;
	/** The call never reported an end (a running command or a server). */
	open?: boolean;
	exitCode?: number;
	output?: string;
	category?: ToolCall["category"];
};
type FileSpec2 = { path: string; minutesAgo: number; action: "read" | "edit"; open?: boolean };
type PromptSpec = { role: Prompt["role"]; origin: Prompt["origin"]; minutesAgo: number; text: string };
type ServerSpec = { command: string; port: number; startedMinutesAgo: number; stoppedMinutesAgo?: number };
type EventSpec = Omit<SessionEvent, "at" | "id"> & { minutesAgo: number; id: string };
type SegmentSpec = { state: string; fromMinutesAgo: number; toMinutesAgo: number | null };
type Activity = { calls: CallSpec[]; files: FileSpec2[]; prompts: PromptSpec[]; servers: ServerSpec[]; events: EventSpec[]; segments: SegmentSpec[] };

// Delegient sends its standing rules in English whatever the app language; only the task is in the person's language.
const SYSTEM_RULES =
	"You are a worker of Delegient. Work only on your sub-issue and open one pull request against the issue branch, never against main.\n\nProject rules (AGENTS.md):\n- Every change comes with tests.\n- No AI attribution in commits or in the pull request.\n- Never write a secret to disk in plain text.\n\nSettings: reasoning medium. Repository: acme/app, default branch main.";

const TASKS: Record<number, string> = {
	41: "Implementa el sub-issue #41 «Endpoints OAuth en el daemon» sobre la rama feat/40-login-social.\n\nAlcance: solo backend. La pantalla de inicio de sesión es de #42; no la toques.\n\nCriterios: los dos proveedores devuelven un usuario válido y los errores de OAuth tienen un mensaje claro. Incluye tests.\n\nEntrega: abre el PR contra feat/40-login-social, no contra main, y no integres nada.",
	42: "Implementa el sub-issue #42 «Botones de inicio de sesión» sobre la rama feat/40-login-social.\n\nAlcance: solo la interfaz. Usa los endpoints de #41 cuando estén; no toques el backend.\n\nCriterios: botones según DESIGN.md, textos por el sistema de traducciones y tests de cada estado.\n\nEntrega: abre el PR contra feat/40-login-social, no contra main, y no integres nada.",
	43: "Implementa el sub-issue #43 «Guardar sesión y refrescar token» sobre la rama feat/40-login-social.\n\nContexto: #41 ya está integrado y expone /auth/callback y el tipo Session en backend/internal/auth/oauth.go. Úsalos; no los cambies.\n\nAlcance: refresh.go (nuevo), session_store.go y frontend/src/renderer/lib/auth.ts. No toques la pantalla de inicio de sesión: es de #42.\n\nCriterios: el token se renueva 5 minutos antes de caducar y cerrar sesión borra el token guardado. Incluye tests.\n\nEntrega: abre el PR contra feat/40-login-social, no contra main, y no integres nada.",
};

const taskPrompt = (number: number, minutesAgo: number): PromptSpec => ({
	role: "task",
	origin: "orchestrator",
	minutesAgo,
	text: TASKS[number] ?? REQUESTS[number] ?? "",
});

const GO_TEST_FAIL = "--- FAIL: TestRefreshBeforeExpiry (0.00s)\n    refresh_test.go:14: undefined: NeedsRefresh\n--- FAIL: TestLogoutClearsStore (0.00s)\n    refresh_test.go:27: undefined: Manager.Logout\nFAIL\tdelegient/internal/auth\t0.412s";

const ACTIVITY: Record<number, Activity> = {
	41: {
		calls: [
			{ kind: "skill", minutesAgo: 199, name: "superpowers:test-driven-development" },
			{ kind: "mcp", minutesAgo: 196, mcpServer: "context7", name: "query-docs", summary: "Documentación de golang.org/x/oauth2: PKCE y el intercambio del código" },
			{ kind: "command", minutesAgo: 188, command: "go test ./internal/auth/...", seconds: 3, exitCode: 1, output: GO_TEST_FAIL, category: "test", summary: "Corre los tests del paquete de autenticación" },
			{ kind: "command", minutesAgo: 168, command: "go test ./internal/auth/...", seconds: 4.2, exitCode: 0, output: "ok  \tdelegient/internal/auth\t0.981s", category: "test" },
			{ kind: "command", minutesAgo: 149, command: "git push origin orchestrator/sub-41/root", seconds: 2, exitCode: 0, category: "git" },
		],
		files: [
			{ path: "backend/internal/auth/session.go", minutesAgo: 197, action: "read" },
			{ path: "backend/internal/auth/oauth_test.go", minutesAgo: 192, action: "edit" },
			{ path: "backend/internal/auth/oauth.go", minutesAgo: 185, action: "edit" },
		],
		prompts: [{ role: "system", origin: "delegient", minutesAgo: 200, text: SYSTEM_RULES }, taskPrompt(41, 200)],
		servers: [],
		events: [
			{ id: "pr:56:ci", type: "pr_ci", prNumber: 56, ci: "passing", minutesAgo: 140 },
			{ id: "review:run-41-1", type: "review", round: 1, verdict: "approved", status: "completed", minutesAgo: 130 },
			{ id: "pr:56:state", type: "pr_state", prNumber: 56, prState: "merged", minutesAgo: 120 },
		],
		segments: [
			{ state: "queued", fromMinutesAgo: 205, toMinutesAgo: 200 },
			{ state: "working", fromMinutesAgo: 200, toMinutesAgo: 148 },
			{ state: "waiting_ci", fromMinutesAgo: 148, toMinutesAgo: 138 },
			{ state: "in_review", fromMinutesAgo: 138, toMinutesAgo: 122 },
			{ state: "ready_to_integrate", fromMinutesAgo: 122, toMinutesAgo: 120 },
			{ state: "integrated", fromMinutesAgo: 120, toMinutesAgo: 119 },
		],
	},
	42: {
		calls: [
			{ kind: "command", minutesAgo: 55, command: "npm run lint", seconds: 12, exitCode: 0, category: "lint", output: "> lint\n> eslint .\n\n0 problems" },
			{ kind: "command", minutesAgo: 45, command: "npm run frontend:typecheck", seconds: 38, exitCode: 2, category: "typecheck", output: "src/renderer/components/SignIn.tsx(14,9): error TS2322: Type 'string' is not assignable to type 'number'.", summary: "" },
			{ kind: "command", minutesAgo: 30, command: "npm run dev:web", open: true, category: "build", summary: "Levanta la app en modo desarrollo para probarla en el navegador", output: "  VITE v6.2.0  ready in 812 ms\n  ➜  Local:   http://localhost:5173/" },
			{ kind: "mcp", minutesAgo: 28, mcpServer: "playwright", name: "browser_navigate", summary: "Abrió localhost:5173/sign-in" },
			{ kind: "mcp", minutesAgo: 27, mcpServer: "playwright", name: "browser_take_screenshot", summary: "" },
			{ kind: "command", minutesAgo: 1, command: "npm run frontend:typecheck", open: true, category: "typecheck" },
		],
		files: [
			{ path: "DESIGN.md", minutesAgo: 73, action: "read" },
			{ path: "frontend/src/renderer/components/ui/button.tsx", minutesAgo: 72, action: "read" },
			{ path: "frontend/src/renderer/components/SignIn.tsx", minutesAgo: 68, action: "edit" },
			{ path: "frontend/src/renderer/components/SignIn.tsx", minutesAgo: 0.4, action: "edit", open: true },
		],
		prompts: [{ role: "system", origin: "delegient", minutesAgo: 75, text: SYSTEM_RULES }, taskPrompt(42, 75)],
		servers: [{ command: "npm run dev:web", port: 5173, startedMinutesAgo: 30 }],
		events: [],
		segments: [
			{ state: "queued", fromMinutesAgo: 78, toMinutesAgo: 75 },
			{ state: "working", fromMinutesAgo: 75, toMinutesAgo: 50 },
			{ state: "stopped", fromMinutesAgo: 50, toMinutesAgo: 20 },
			{ state: "working", fromMinutesAgo: 20, toMinutesAgo: null },
		],
	},
	43: {
		calls: [
			{ kind: "skill", minutesAgo: 109, name: "superpowers:test-driven-development" },
			{ kind: "mcp", minutesAgo: 104, mcpServer: "context7", name: "query-docs", summary: "golang.org/x/oauth2: renovación de tokens" },
			{ kind: "command", minutesAgo: 98, command: "go test ./internal/auth/...", seconds: 3.1, exitCode: 1, category: "test", output: GO_TEST_FAIL, summary: "Corre los tests del paquete de autenticación" },
			{ kind: "command", minutesAgo: 90, command: "go test ./internal/auth/...", seconds: 4.2, exitCode: 0, category: "test", output: "ok  \tdelegient/internal/auth\t0.981s" },
			{ kind: "command", minutesAgo: 56, command: "npm run frontend:typecheck", seconds: 38, exitCode: 0, category: "typecheck", output: "> frontend:typecheck\n> tsgo --noEmit" },
			{ kind: "command", minutesAgo: 52, command: "npm run dev:web", open: true, category: "build", summary: "Levanta la app en modo desarrollo para probarla en el navegador", output: "  VITE v6.2.0  ready in 812 ms\n  ➜  Local:   http://localhost:5173/" },
			{ kind: "command", minutesAgo: 33, command: "git push origin orchestrator/sub-43/root", seconds: 2, exitCode: 0, category: "git", summary: "Sube sus commits a GitHub" },
			{ kind: "mcp", minutesAgo: 18, mcpServer: "context7", name: "query-docs", summary: "zalando/go-keyring: guardar un secreto en el llavero" },
			{ kind: "mcp", minutesAgo: 17, mcpServer: "context7", name: "resolve-library-id", summary: "" },
			{ kind: "mcp", minutesAgo: 12, mcpServer: "linear", name: "get_issue", summary: "Leyó la incidencia #40 con el alcance del login social" },
			{ kind: "command", minutesAgo: 2, command: "go test ./internal/auth/... -run TestSessionStore", open: true, category: "test" },
		],
		files: [
			{ path: "backend/internal/auth/oauth.go", minutesAgo: 108, action: "read" },
			{ path: "backend/internal/auth/session.go", minutesAgo: 107.5, action: "read" },
			{ path: "frontend/src/renderer/lib/auth.ts", minutesAgo: 107, action: "read" },
			{ path: "backend/internal/auth/token.go", minutesAgo: 106.5, action: "read" },
			{ path: "backend/internal/auth/oauth_test.go", minutesAgo: 106, action: "read" },
			{ path: "backend/internal/config/config.go", minutesAgo: 105.5, action: "read" },
			{ path: "backend/internal/auth/refresh_test.go", minutesAgo: 101, action: "edit" },
			{ path: "backend/internal/auth/refresh.go", minutesAgo: 94, action: "edit" },
			{ path: "backend/internal/auth/session_store.go", minutesAgo: 66, action: "edit" },
			{ path: "backend/internal/auth/session_store.go", minutesAgo: 14, action: "edit", open: true },
		],
		prompts: [
			{ role: "system", origin: "delegient", minutesAgo: 110, text: SYSTEM_RULES },
			taskPrompt(43, 110),
			{ role: "correction", origin: "orchestrator", minutesAgo: 21, text: "Correcciones que pidió el revisor en tu PR:\n\n1. Guardar el token en el llavero del sistema, no en texto plano (session_store.go:25).\n2. Añadir un test de renovación con el reloj adelantado.\n\nSube los cambios al mismo PR #58." },
			{ role: "correction", origin: "person", minutesAgo: 12, text: "Asegúrate también de que cerrar sesión borra el token guardado." },
		],
		servers: [{ command: "npm run dev:web", port: 5173, startedMinutesAgo: 52, stoppedMinutesAgo: 46 }],
		events: [
			{ id: "pr:58:state", type: "pr_state", prNumber: 58, prState: "open", minutesAgo: 32 },
			{ id: "pr:58:ci", type: "pr_ci", prNumber: 58, ci: "passing", minutesAgo: 28 },
			{ id: "review:run-43-1", type: "review", round: 1, verdict: "changes_requested", status: "completed", minutesAgo: 22 },
		],
		segments: [
			{ state: "waiting_deps", fromMinutesAgo: 115, toMinutesAgo: 110 },
			{ state: "working", fromMinutesAgo: 110, toMinutesAgo: 33 },
			{ state: "waiting_ci", fromMinutesAgo: 33, toMinutesAgo: 28 },
			{ state: "in_review", fromMinutesAgo: 28, toMinutesAgo: 22 },
			{ state: "fixing", fromMinutesAgo: 22, toMinutesAgo: null },
		],
	},
	44: { calls: [], files: [], prompts: [], servers: [], events: [], segments: [{ state: "waiting_deps", fromMinutesAgo: 205, toMinutesAgo: null }] },
};

function activityOf(scenario: WorkflowDemoScenario, sessionId: string): Activity | null {
	const number = workerNumber(sessionId);
	if (number === null || scenario === "created") return null;
	return ACTIVITY[number] ?? null;
}

const callId = (number: number, index: number) => `call-${number}-${index}`;

function toToolCall(spec: CallSpec, id: string, now: number): ToolCall {
	const startedMs = now - spec.minutesAgo * 60_000;
	const ended = spec.open ? null : new Date(startedMs + (spec.seconds ?? 1) * 1000).toISOString();
	const command = spec.kind === "command";
	return {
		category: spec.category ?? "",
		command: spec.command ?? "",
		durationMs: spec.open ? null : Math.round((spec.seconds ?? 1) * 1000),
		endedAt: ended,
		exitCode: spec.open ? null : (spec.exitCode ?? null),
		failed: !spec.open && (spec.exitCode ?? 0) !== 0,
		id,
		kind: spec.kind,
		mcpServer: spec.mcpServer ?? "",
		name: spec.name ?? (command ? "Bash" : ""),
		output: spec.output ?? "",
		outputTruncated: spec.output === GO_TEST_FAIL && spec.minutesAgo === 98,
		startedAt: new Date(startedMs).toISOString(),
		summary: spec.summary ?? "",
	};
}

// Delegient composes the orchestrator's standing rules in English too; the person's messages are in their own language.
const ORCHESTRATOR_RULES =
	"You are the orchestrator of the project. You do not write code: you plan and coordinate workers.\n\n1. Open a parent issue and its issue branch, and open the final pull request against main as a draft.\n2. Split the work into native sub-issues, one per worker.\n3. Every sub-pull request passes CI and its reviewer before you integrate it into the issue branch. Never integrate into main.\n\nProject rules (AGENTS.md):\n- Every change comes with tests.\n- No AI attribution in commits or in the pull request.\n\nSettings: up to 4 workers at a time. Repository: acme/app, default branch main.";

const PERSON_REQUESTS = [
	"Quiero que los usuarios puedan iniciar sesión con Google y con GitHub. La sesión tiene que guardarse y renovarse sola, sin pedir otra vez el inicio de sesión cada hora.",
	"Los tests de extremo a extremo déjalos para el final, cuando todo lo demás esté integrado.",
];

/** What the orchestrator session was told: Delegient's rules, the person's request and, once it is running, a later message. */
export function demoOrchestratorPrompts(scenario: WorkflowDemoScenario, now: number): Prompt[] {
	if (scenario === "created") return [];
	const base: Prompt[] = [
		{ createdAt: at(now, 212), id: 1, origin: "delegient", role: "system", text: ORCHESTRATOR_RULES },
		{ createdAt: at(now, 212), id: 2, origin: "person", role: "task", text: PERSON_REQUESTS[0] as string },
	];
	return [...base, { createdAt: at(now, 170), id: 3, origin: "person", role: "correction", text: PERSON_REQUESTS[1] as string }];
}

/** The prompts delivered to a worker's agent: Delegient's standing rules, the task and later corrections. */
export function demoDeliveredPrompts(scenario: WorkflowDemoScenario, sessionId: string, now: number): Prompt[] {
	if (workerNumber(sessionId) === null) return demoOrchestratorPrompts(scenario, now);
	const activity = activityOf(scenario, sessionId);
	return (activity?.prompts ?? []).map((prompt, index) => ({ createdAt: at(now, prompt.minutesAgo), id: index + 1, origin: prompt.origin, role: prompt.role, text: prompt.text }));
}

/** A page of tool calls of one kind, newest first, as the route pages them (`before` is exclusive). */
export function demoToolCalls(scenario: WorkflowDemoScenario, sessionId: string, now: number, kind: ToolCall["kind"], before: string | undefined, limit: number): ToolCall[] {
	const number = workerNumber(sessionId);
	const activity = activityOf(scenario, sessionId);
	if (number === null || !activity) return [];
	return activity.calls
		.map((spec, index) => toToolCall(spec, callId(number, index), now))
		.filter((call) => call.kind === kind && (before === undefined || Date.parse(call.startedAt) < Date.parse(before)))
		.sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))
		.slice(0, limit);
}

export function demoServers(scenario: WorkflowDemoScenario, sessionId: string, now: number): Server[] {
	const activity = activityOf(scenario, sessionId);
	return (activity?.servers ?? []).map((server, index) => ({
		command: server.command,
		id: index + 1,
		port: server.port,
		running: server.stoppedMinutesAgo === undefined,
		startedAt: at(now, server.startedMinutesAgo),
		stoppedAt: server.stoppedMinutesAgo === undefined ? null : at(now, server.stoppedMinutesAgo),
		url: `http://localhost:${server.port}/`,
	}));
}

/** Approximate per-MCP usage: every variant is visible (measured with cost, size estimate without cost, only uses). */
export function demoMcpUsage(scenario: WorkflowDemoScenario, sessionId: string): Schemas["MCPServerUsageResponse"][] {
	const number = workerNumber(sessionId);
	if (number === null || !activityOf(scenario, sessionId)) return [];
	if (number === 43) {
		return [
			{ approximate: true, basis: "measured_delta", bytes: 8000, costKind: "reported", costNanos: 1_500_000, injectedTokens: 2400, server: "context7", sizedCalls: 2, tokens: { cacheRead: 7200, cacheWrite: 500, uncachedInput: 1900 }, uses: 3 },
			{ approximate: true, basis: "size_estimate", bytes: 42_000, injectedTokens: 10_500, server: "linear", sizedCalls: 1, tokens: { uncachedInput: 10_500 }, uses: 1 },
		];
	}
	if (number === 42) return [{ approximate: true, server: "playwright", uses: 2 }];
	return [];
}

/** The skills the worker's agent can load; only some carry a description, as in the real catalog. */
export function demoSkills(): Schemas["ConversationSkillResponse"][] {
	return [
		{ description: "Use when implementing any feature or bugfix, before writing implementation code.", displayName: "Test-driven development", kind: "skill", name: "superpowers:test-driven-development" },
		{ displayName: "frontend-design", kind: "skill", name: "frontend-design:frontend-design" },
	];
}

/** The merged timeline, newest first, and the file being edited right now. */
export function demoEvents(scenario: WorkflowDemoScenario, sessionId: string, now: number): Schemas["ListSessionEventsResponse"] {
	const number = workerNumber(sessionId);
	const activity = activityOf(scenario, sessionId);
	if (number === null || !activity) return { currentFile: null, events: [], serverNow: new Date(now).toISOString() };
	const events: SessionEvent[] = [];
	activity.calls.forEach((spec, index) => {
		const call = toToolCall(spec, callId(number, index), now);
		events.push({
			at: call.startedAt,
			command: call.command || undefined,
			endedAt: call.endedAt,
			exitCode: call.exitCode,
			failed: call.failed,
			id: `tool:${call.id}`,
			mcpServer: call.mcpServer || undefined,
			name: call.name,
			type: call.kind,
		});
	});
	activity.files.forEach((file, index) => {
		const startedMs = now - file.minutesAgo * 60_000;
		events.push({ at: new Date(startedMs).toISOString(), endedAt: file.open ? null : new Date(startedMs + 4000).toISOString(), id: `file:${number}-${index}`, name: file.action === "read" ? "Read" : "Edit", path: file.path, type: file.action === "read" ? "file_read" : "file_edit" });
	});
	activity.prompts.forEach((prompt, index) => events.push({ at: at(now, prompt.minutesAgo), id: `prompt:${index + 1}`, origin: prompt.origin, role: prompt.role, type: "prompt" }));
	for (const { minutesAgo, ...event } of activity.events) events.push({ ...event, at: at(now, minutesAgo) });
	events.sort((a, b) => Date.parse(b.at) - Date.parse(a.at) || b.id.localeCompare(a.id));
	const editing = activity.files.find((file) => file.open);
	return {
		currentFile: editing ? { action: "edit", path: editing.path, since: at(now, editing.minutesAgo) } : null,
		events,
		serverNow: new Date(now).toISOString(),
	};
}

/** The time segments of one node; in a finished plan every segment is closed. */
export function demoSegments(scenario: WorkflowDemoScenario, nodeId: string, now: number): Schemas["WorkflowSegment"][] {
	const number = Number(/^node-(\d+)$/.exec(nodeId)?.[1]);
	const activity = scenario === "created" || !Number.isFinite(number) ? null : (ACTIVITY[number] ?? null);
	return (activity?.segments ?? []).map((segment, index) => ({
		endedAt: segment.toMinutesAgo === null ? (scenario === "done" ? at(now, 0) : null) : at(now, segment.toMinutesAgo),
		id: number * 100 + index,
		nodeId,
		startedAt: at(now, segment.fromMinutesAgo),
		state: segment.state,
		subjectId: `worker-${number}`,
		subjectKind: "worker" as const,
	}));
}

/** What the daemon sums from a node's segments: stopped and final states count for nothing, open segments run to `now`. */
function sumSegments(segments: readonly Schemas["WorkflowSegment"][], now: number): Schemas["WorkflowNodeTime"] & { nodeId: string } {
	const total = { elapsedSeconds: 0, nodeId: segments[0]?.nodeId ?? "", reworkSeconds: 0, waitSeconds: 0, workSeconds: 0 };
	for (const segment of segments) {
		const seconds = Math.max(0, Math.floor(((segment.endedAt ? Date.parse(segment.endedAt) : now) - Date.parse(segment.startedAt)) / 1000));
		const kind = segmentClass(segment.state);
		if (kind === "work") {
			total.workSeconds += seconds;
			total.elapsedSeconds += seconds;
			if (segment.state === "fixing") total.reworkSeconds += seconds;
		} else if (kind === "wait") {
			total.waitSeconds += seconds;
			total.elapsedSeconds += seconds;
		}
	}
	return total;
}

/** One node's segments with the totals the daemon would report for them. */
export function demoNodeTime(scenario: WorkflowDemoScenario, nodeId: string, now: number): { segments: Schemas["WorkflowSegment"][]; perNode: Schemas["WorkflowNodeTime"] | null; serverNow: string } {
	const segments = demoSegments(scenario, nodeId, now);
	return { perNode: segments.length > 0 ? { ...sumSegments(segments, now), nodeId } : null, segments, serverNow: new Date(now).toISOString() };
}

/** When the demo plan was planned, in minutes before now: a little before its first worker started. */
export const DEMO_PLAN_STARTED_MINUTES_AGO = 210;
const DEMO_PLAN_FINISHED_MINUTES_AGO = 1;
const DEMO_NODE_NUMBERS = [41, 42, 43, 44];

const sumUsage = (list: Schemas["WorkflowUsageResponse"][]): Schemas["WorkflowUsageResponse"] => {
	const total = list.reduce(
		(sum, usage) => ({ cache: sum.cache + usage.cacheReadTokens, write: sum.write + usage.cacheWriteTokens, uncached: sum.uncached + usage.uncachedInputTokens, output: sum.output + usage.outputTokens, nanos: sum.nanos + usage.costNanos }),
		{ cache: 0, write: 0, uncached: 0, output: 0, nanos: 0 },
	);
	return { available: list.length > 0, cacheHitRatio: total.cache / Math.max(1, total.cache + total.write + total.uncached), cacheReadTokens: total.cache, cacheWriteTokens: total.write, costKind: list.length > 0 ? "reported" : "none", costNanos: total.nanos, outputTokens: total.output, uncachedInputTokens: total.uncached };
};

/** What the daemon would total for the whole demo plan: the sums of its nodes' time, the estimate only when every node has one. */
export function demoPlanTotals(scenario: WorkflowDemoScenario, now: number): Schemas["WorkflowTotals"] {
	const started = scenario === "midflight" || scenario === "done";
	const sums = started ? DEMO_NODE_NUMBERS.map((number) => sumSegments(demoSegments(scenario, `node-${number}`, now), now)) : [];
	const work = sums.reduce((sum, node) => sum + node.workSeconds, 0);
	const elapsed = started ? ((scenario === "done" ? DEMO_PLAN_STARTED_MINUTES_AGO - DEMO_PLAN_FINISHED_MINUTES_AGO : DEMO_PLAN_STARTED_MINUTES_AGO) * 60) : 0;
	const estimate = started ? DEMO_NODE_NUMBERS.reduce((sum, number) => sum + (DEMO_ESTIMATE_MINUTES[number] ?? 0) * 60, 0) : null;
	return {
		agentWorkSeconds: work,
		estimateSeconds: estimate,
		issueElapsedSeconds: elapsed,
		overrun: estimate !== null && work > estimate * 2,
		parallelFactor: elapsed > 0 ? work / elapsed : 1,
		reworkSeconds: sums.reduce((sum, node) => sum + node.reworkSeconds, 0),
		usage: sumUsage(started ? Object.values(DEMO_USAGE) : []),
		waitSeconds: sums.reduce((sum, node) => sum + node.waitSeconds, 0),
	};
}

/** The whole plan's time as `GET /workflow-plans/{id}/time` answers it: every node's segments, sums and the totals. */
export function demoPlanTime(scenario: WorkflowDemoScenario, now: number): Schemas["WorkflowTimeResponse"] {
	const started = scenario === "midflight" || scenario === "done";
	const ids = started ? DEMO_NODE_NUMBERS.map((number) => `node-${number}`) : [];
	const segments = ids.flatMap((id) => demoSegments(scenario, id, now));
	const perNode = ids.flatMap((id) => {
		const own = segments.filter((segment) => segment.nodeId === id);
		return own.length > 0 ? [{ ...sumSegments(own, now), nodeId: id }] : [];
	});
	return { perNode, segments, serverNow: new Date(now).toISOString(), totals: demoPlanTotals(scenario, now) };
}

/** The orchestrator session's agent line; a worker session reports none (its node carries its own). */
export function demoSessionView(_scenario: WorkflowDemoScenario, sessionId: string): { harness: string; model: string; effort: string } | null {
	return workerNumber(sessionId) === null ? { effort: "high", harness: "claude-code", model: "claude-opus-5-5" } : null;
}

type NodeMetrics = { timing: Schemas["WorkflowTiming"]; estimateSeconds: number | null; usage: Schemas["WorkflowUsageResponse"] };

const DEMO_ESTIMATE_MINUTES: Record<number, number> = { 41: 45, 42: 50, 43: 45, 44: 30 };
const NO_USAGE: Schemas["WorkflowUsageResponse"] = { available: false, cacheHitRatio: 0, cacheReadTokens: 0, cacheWriteTokens: 0, costKind: "none", costNanos: 0, outputTokens: 0, uncachedInputTokens: 0 };
const usageOf = (uncached: number, cacheRead: number, cacheWrite: number, output: number, dollars: number, costKind: "reported" | "calculated"): Schemas["WorkflowUsageResponse"] => ({
	available: true,
	cacheHitRatio: cacheRead / (uncached + cacheRead + cacheWrite),
	cacheReadTokens: cacheRead,
	cacheWriteTokens: cacheWrite,
	costKind,
	costNanos: Math.round(dollars * 1e9),
	outputTokens: output,
	uncachedInputTokens: uncached,
});
const DEMO_USAGE: Record<number, Schemas["WorkflowUsageResponse"]> = {
	41: usageOf(96_300, 640_000, 51_200, 22_800, 1.92, "reported"),
	42: usageOf(120_500, 820_000, 60_300, 31_100, 2.41, "calculated"),
	43: usageOf(182_400, 1_310_000, 96_500, 41_200, 3.84, "reported"),
};

/**
 * The time and usage a demo worker's plan node carries, so the plan fixture and the Tiempo/Consumo tabs agree.
 * #42 has a «Detenido» gap, #43 runs well past its estimate, #44 has not started. Null for a number the demo does not model.
 */
export function demoNodeMetrics(number: number, state: string, now: number): NodeMetrics | null {
	const specs = ACTIVITY[number]?.segments;
	if (!specs || (state === "waiting_deps" && number !== 44)) return null;
	const finished = state === "integrated";
	const segments = demoSegments(finished ? "done" : "midflight", `node-${number}`, now);
	const sum = sumSegments(segments, now);
	const estimate = DEMO_ESTIMATE_MINUTES[number] ?? null;
	return {
		estimateSeconds: estimate === null ? null : estimate * 60,
		timing: { elapsedSeconds: sum.elapsedSeconds, overrun: estimate !== null && sum.workSeconds > estimate * 60 * 2, reworkSeconds: sum.reworkSeconds, waitSeconds: sum.waitSeconds, workSeconds: sum.workSeconds },
		usage: DEMO_USAGE[number] ?? NO_USAGE,
	};
}

type ToolCapabilities = Schemas["AgentToolCapabilities"];
type ToolField = ToolCapabilities["fields"][number];

const TOOL_FIELDS: ToolField["field"][] = ["id", "kind", "tool_name", "mcp", "command", "output_excerpt", "file_paths", "started_at", "ended_at", "status", "exit_code", "response_bytes", "subagent"];

/**
 * What the daemon declares for the two agents of the demo, as `backend/internal/toolevents/capabilities.go` does:
 * Claude Code records the skill kind, Codex does not (its rollout has none), so #42 (Codex) says so in Actividad.
 */
export function demoToolCapabilities(): ToolCapabilities[] {
	const fields = (source: "hook" | "transcript", kind: string): ToolField[] => TOOL_FIELDS.map((field) => ({ field, source, status: "provided", ...(field === "kind" ? { reason: kind } : {}) }));
	return [
		{
			agent: "claude-code",
			fields: fields("hook", "command, mcp, skill, read, edit, search, web and subagent; other tools such as TodoWrite are not recorded"),
			group: "G1 Claude-shaped hooks",
			kinds: ["command", "mcp", "read", "edit", "search", "web", "subagent", "skill", "other"],
			sources: [{ source: "hook", status: "provided", kinds: ["command", "mcp", "read", "edit", "search", "web", "subagent", "skill"] }, { source: "transcript", status: "not_yet", reason: "the session transcript is read for usage, not for tool calls", kinds: [] }, { source: "chat", status: "provided", reason: "ACP: MCP, skill and subagent calls from Claude's own tool name", kinds: ["command", "mcp", "read", "edit", "search", "web", "subagent", "skill", "other"] }],
			status: "provided",
		},
		{
			agent: "codex",
			fields: fields("transcript", "command, mcp, edit, read (view_image), web (web search) and subagent; reasoning, messages and sleeps are not recorded"),
			group: "G2 Codex",
			kinds: ["command", "mcp", "read", "edit", "web", "subagent", "other"],
			sources: [{ source: "hook", status: "not_yet", reason: "the hooks match spawn_agent only", kinds: [] }, { source: "transcript", status: "provided", kinds: ["command", "mcp", "read", "edit", "web", "subagent"] }, { source: "chat", status: "provided", reason: "app-server: server, tool, exit code and duration as Codex reports them", kinds: ["command", "mcp", "edit", "web", "subagent", "other"] }],
			status: "provided",
		},
	];
}

/** Every demo worker runs in the terminal UI. */
export function demoSessionMode(_scenario: WorkflowDemoScenario, _sessionId: string): "tui" {
	return "tui";
}
