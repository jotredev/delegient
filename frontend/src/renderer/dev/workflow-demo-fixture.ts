/**
 * DEV-only demo data for the workflow map. Never imported statically from product
 * code: `useSessionWorkflowPlanQuery` loads it through a dynamic `import()` inside
 * its `IS_DEV` branch so production builds drop it. Typed against the generated
 * schema so a drift in the daemon contract fails `npm run frontend:typecheck`.
 *
 * Switch scenario from the renderer DevTools console:
 *   localStorage.setItem("delegient.dev.workflowDemo", "midflight"); location.reload()
 * or launch the dev app already on one with `VITE_WORKFLOW_DEMO=midflight` (localStorage wins).
 */
import type { components } from "../../api/schema";

type Schemas = components["schemas"];
export type WorkflowPlan = Schemas["WorkflowPlan"];
type Node = Schemas["WorkflowNodeResponse"];
type NodeState = Node["state"];
type Reviewer = Schemas["WorkflowReviewerResponse"];
type Round = Schemas["WorkflowRoundResponse"];
type FinalPr = Schemas["WorkflowFinalPR"];

export type WorkflowDemoScenario = "created" | "midflight" | "done" | "long";

const STORAGE_KEY = "delegient.dev.workflowDemo";
const SCENARIOS: readonly WorkflowDemoScenario[] = ["created", "midflight", "done", "long"];

export function workflowDemoScenarioFromStorage(): WorkflowDemoScenario | null {
	try {
		const value = globalThis.localStorage?.getItem(STORAGE_KEY);
		return SCENARIOS.find((scenario) => scenario === value) ?? null;
	} catch {
		return null;
	}
}

/**
 * The scenario to show, or null for real data: localStorage first, then `VITE_WORKFLOW_DEMO`.
 * Both sit behind the literal `import.meta.env.DEV`, so a production build can never read either.
 */
export function workflowDemoScenario(): WorkflowDemoScenario | null {
	if (!import.meta.env.DEV) return null;
	const fromStorage = workflowDemoScenarioFromStorage();
	if (fromStorage) return fromStorage;
	const fromEnv = import.meta.env.VITE_WORKFLOW_DEMO;
	return SCENARIOS.find((scenario) => scenario === fromEnv) ?? null;
}

const ISSUE_BRANCH = "feat/40-login-social";
const usage: Schemas["WorkflowUsageResponse"] = {
	available: false,
	cacheHitRatio: 0,
	cacheReadTokens: 0,
	cacheWriteTokens: 0,
	costKind: "none",
	costNanos: 0,
	outputTokens: 0,
	uncachedInputTokens: 0,
};

type Spec = {
	number: number;
	title: string;
	state: NodeState;
	kind?: Node["kind"];
	agent?: string;
	dependsOn?: number[];
	reviewer?: { state: Reviewer["state"]; agent: string; rounds?: Round["verdict"][] } | null;
	pr?: number;
};

const nodeId = (n: number) => `node-${n}`;

function round(index: number, verdict: Round["verdict"], now: number): Round {
	return {
		body: "",
		commit: ["9b21d4e", "a1f3c9e", "c90a4f2"][index] ?? "0000000",
		createdAt: new Date(now - 3_600_000).toISOString(),
		round: index + 1,
		ruleChecks: [],
		runId: `run-${index + 1}`,
		status: verdict === "" ? "running" : "completed",
		verdict,
	};
}

type Git = NonNullable<Node["git"]>;
type Brief = NonNullable<Node["brief"]>;

/** What the daemon observed on each demo worker's branch (#44); #44 never started so it has none. */
function demoGit(number: number, now: number): Git | undefined {
	const base = ISSUE_BRANCH;
	const branch = `orchestrator/sub-${number}/root`;
	const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString();
	switch (number) {
		case 41: return { base, behindBase: 0, branch, commits: 2, lastPushedAt: ago(140), remoteBranch: `origin/${branch}`, unpushedCommits: 0 };
		case 42: return { base, behindBase: 2, branch, commits: 1, lastPushedAt: null, remoteBranch: "", unpushedCommits: 1 };
		case 43: return { base, behindBase: 0, branch, commits: 3, lastPushedAt: ago(30), remoteBranch: `origin/${branch}`, unpushedCommits: 1 };
		default: return undefined;
	}
}

/** The brief the orchestrator reported for each demo worker (#44). */
function demoBrief(number: number): Brief | undefined {
	switch (number) {
		case 41: return {
			body: "Create the endpoints that start the Google and GitHub sign in and receive the provider's callback.",
			criteria: [
				{ howChecked: "Contract tests against both providers", status: "met", text: "Both providers return a valid user" },
				{ howChecked: "Unit test of the error mapping", status: "met", text: "OAuth errors carry a clear message" },
			],
			plannedFiles: ["backend/internal/auth/oauth.go", "backend/internal/httpd/controllers/auth.go"],
		};
		case 42: return {
			body: "Build the sign in screen with the Google and GitHub buttons and their loading and error states.",
			criteria: [
				{ howChecked: "Review against DESIGN.md", status: "pending", text: "Buttons follow DESIGN.md" },
				{ howChecked: "Translation parity test", status: "", text: "Every text goes through the translation system" },
			],
			plannedFiles: ["frontend/src/renderer/components/SignIn.tsx"],
		};
		case 43: return {
			body: "Keep the session safe and renew the token five minutes before it expires.",
			criteria: [
				{ howChecked: "Unit test with the clock moved forward", status: "met", text: "The token is renewed 5 minutes before it expires" },
				{ howChecked: "Reviewer rule check: no secrets in plain text", status: "unmet", text: "The stored token is not readable as plain text" },
				{ howChecked: "go test ./internal/auth/...", status: "pending", text: "Signing out deletes the stored token" },
			],
			plannedFiles: ["backend/internal/auth/refresh.go", "backend/internal/auth/session_store.go", "frontend/src/renderer/lib/auth.ts"],
		};
		default: return undefined;
	}
}

function buildNodes(specs: Spec[], now: number): Node[] {
	const stateOf = new Map(specs.map((s) => [s.number, s.state]));
	return specs.map((spec, position) => {
		const reviewer: Reviewer | null = spec.reviewer
			? {
					agent: spec.reviewer.agent,
					reviewId: `review-${spec.number}`,
					rounds: (spec.reviewer.rounds ?? []).map((verdict, i) => ({ ...round(i, verdict, now), ...(spec.number === 43 ? { threadIds: ["thread-1", "thread-2"] } : {}) })),
					ruleChecksAvailable: true,
					state: spec.reviewer.state,
				}
			: null;
		const hasPr = spec.pr !== undefined;
		const git = spec.state === "waiting_deps" || spec.state === "queued" ? undefined : demoGit(spec.number, now);
		const brief = demoBrief(spec.number);
		return {
			...(git ? { git } : {}),
			...(brief ? { brief } : {}),
			agent: spec.agent ?? "claude-code",
			branch: spec.state === "waiting_deps" || spec.state === "queued" ? "" : `orchestrator/sub-${spec.number}/root`,
			dependencies: (spec.dependsOn ?? []).map((dep) => ({
				integrated: stateOf.get(dep) === "integrated",
				nodeId: nodeId(dep),
				state: stateOf.get(dep) ?? "waiting_deps",
			})),
			dependsOn: (spec.dependsOn ?? []).map(nodeId),
			effort: "medium",
			estimateSeconds: null,
			id: nodeId(spec.number),
			kind: spec.kind ?? "worker",
			model: "",
			position,
			pr: hasPr
				? {
						ci: "passing",
						integrable: { approved: spec.state === "integrated", checksRan: true, ci: true, noConflicts: true },
						mergeability: "mergeable",
						number: spec.pr as number,
						reviewDecision: "",
						state: spec.state === "integrated" ? "merged" : "open",
						targetBranch: ISSUE_BRANCH,
						url: `https://github.com/acme/app/pull/${spec.pr}`,
					}
				: null,
			reviewer,
			state: spec.state,
			stateSince: new Date(now - 8 * 60_000).toISOString(),
			subIssue: { number: spec.number, title: spec.title, url: `https://github.com/acme/app/issues/${spec.number}` },
			timing: { elapsedSeconds: 480, overrun: false, reworkSeconds: 0, waitSeconds: 0, workSeconds: 480 },
			usage,
			workerSessionId: spec.state === "waiting_deps" || spec.state === "queued" ? null : `worker-${spec.number}`,
		};
	});
}

function plan(
	sessionId: string,
	now: number,
	status: WorkflowPlan["status"],
	nodes: Node[],
	finalPr: FinalPr | null,
): WorkflowPlan {
	return {
		defaultBranch: "main",
		estimateSeconds: null,
		finalPr,
		finishedAt: status === "integrated" ? new Date(now - 60_000).toISOString() : null,
		id: `demo-plan-${sessionId}`,
		issue: {
			branch: ISSUE_BRANCH,
			number: 40,
			sync: { behindDefault: 3, lastSyncedAt: null },
			title: "Social login with Google and GitHub",
			url: "https://github.com/acme/app/issues/40",
		},
		nodes,
		orchestratorSessionId: sessionId,
		projectId: "demo-project",
		serverNow: new Date(now).toISOString(),
		startedAt: status === "planning" ? null : new Date(now - 2 * 3_600_000).toISOString(),
		status,
		totals: {
			agentWorkSeconds: 0,
			estimateSeconds: null,
			issueElapsedSeconds: 7200,
			overrun: false,
			parallelFactor: 1,
			reworkSeconds: 0,
			usage,
			waitSeconds: 0,
		},
		updatedAt: new Date(now).toISOString(),
	};
}

const finalPr = (state: FinalPr["state"]): FinalPr => ({
	ci: state === "merged" ? "passing" : "pending",
	mergeability: state === "merged" ? "merged" : "mergeable",
	number: 55,
	reviewDecision: "",
	state,
	url: "https://github.com/acme/app/pull/55",
});

const LONG_TITLES = [
	"Endpoints OAuth en el daemon with a deliberately long title that must wrap",
	"Login buttons with loading and error states for every provider",
	"Session storage in the system keychain and token refresh before expiry",
	"Account linking when the email already exists under another provider",
	"Sign out everywhere and revoke every stored token on the server",
	"Rate limiting and abuse protection for the callback endpoints",
	"Audit log of every sign in, sign out and failed attempt",
	"Settings page to connect and disconnect providers",
	"Onboarding step that explains what each provider can see",
	"Telemetry events for the whole login funnel without personal data",
	"Documentation for the provider setup and local development",
	"End to end tests for the complete login flow",
];

export function workflowDemoPlan(scenario: WorkflowDemoScenario, sessionId: string): WorkflowPlan {
	const now = Date.now();
	const codex = "codex";
	switch (scenario) {
		case "created":
			return plan(
				sessionId,
				now,
				"planning",
				buildNodes(
					[
						{ number: 41, title: "OAuth endpoints in the daemon", state: "queued", reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 42, title: "Login buttons", state: "queued", reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 43, title: "Session and token refresh", state: "waiting_deps", dependsOn: [41], reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 44, title: "End to end tests", state: "waiting_deps", kind: "e2e", dependsOn: [41, 42, 43], reviewer: null },
					],
					now,
				),
				null,
			);
		case "midflight":
			return plan(
				sessionId,
				now,
				"running",
				buildNodes(
					[
						{ number: 41, title: "OAuth endpoints in the daemon", state: "integrated", pr: 56, reviewer: { state: "approved", agent: codex, rounds: ["approved"] } },
						{ number: 42, title: "Login buttons", state: "working", agent: codex, reviewer: { state: "waiting_pr", agent: "" } },
						{
							number: 43,
							title: "Session and token refresh",
							state: "fixing",
							dependsOn: [41],
							pr: 58,
							reviewer: { state: "changes_requested", agent: codex, rounds: ["changes_requested"] },
						},
						{ number: 44, title: "End to end tests", state: "waiting_deps", kind: "e2e", dependsOn: [41, 42, 43], reviewer: null },
					],
					now,
				),
				finalPr("draft"),
			);
		case "done":
			return plan(
				sessionId,
				now,
				"integrated",
				buildNodes(
					[
						{ number: 41, title: "OAuth endpoints in the daemon", state: "integrated", pr: 56, reviewer: { state: "approved", agent: codex, rounds: ["approved"] } },
						{ number: 42, title: "Login buttons", state: "integrated", pr: 57, agent: codex, reviewer: { state: "approved", agent: "claude-code", rounds: ["approved"] } },
						{ number: 43, title: "Session and token refresh", state: "integrated", dependsOn: [41], pr: 58, reviewer: { state: "approved", agent: codex, rounds: ["changes_requested", "approved"] } },
						{ number: 44, title: "End to end tests", state: "integrated", kind: "e2e", dependsOn: [41, 42, 43], pr: 59, reviewer: null },
					],
					now,
				),
				finalPr("merged"),
			);
		case "long": {
			const states: NodeState[] = [
				"integrated", "integrated", "working", "fixing", "in_review", "waiting_ci",
				"waiting_human", "ready_to_integrate", "queued", "failed", "waiting_deps", "waiting_deps",
			];
			const specs: Spec[] = LONG_TITLES.map((title, i) => ({
				number: 41 + i,
				title,
				state: states[i] ?? "queued",
				kind: i === LONG_TITLES.length - 1 ? "e2e" : "worker",
				dependsOn: i === 3 ? [41, 42] : i === LONG_TITLES.length - 1 ? [41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51] : undefined,
				pr: ["queued", "waiting_deps", "working", "failed"].includes(states[i] ?? "") ? undefined : 70 + i,
				reviewer:
					i === LONG_TITLES.length - 1
						? null
						: {
								state: states[i] === "integrated" ? "approved" : states[i] === "in_review" ? "reviewing" : states[i] === "fixing" ? "changes_requested" : "waiting_pr",
								agent: i % 2 === 0 ? codex : "claude-code",
							},
			}));
			return plan(sessionId, now, "running", buildNodes(specs, now), finalPr("draft"));
		}
	}
}
