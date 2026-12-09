/**
 * DEV-only demo data for the workflow detail panels. Like `workflow-demo-fixture.ts` it is never
 * imported statically: `lib/workflow-panel-queries.ts` loads it behind the literal
 * `import.meta.env.DEV`, so production builds drop it. Typed against the generated schema.
 *
 * Worker ids follow the plan fixture: `worker-41` integrated, `worker-42` working (no PR),
 * `worker-43` fixing, `worker-44` not started.
 */
import type { components } from "../../api/schema";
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

/** The worker's pull request, with the checks the CI runs on it. */
export function demoWorkerPrs(scenario: WorkflowDemoScenario, sessionId: string, now: number): DemoPr[] {
	const number = workerNumber(sessionId);
	if (number === null || !hasPr(scenario, number)) return [];
	const prNumber = PR_NUMBER[number] as number;
	const merged = scenario === "done" || number === 41;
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
			commitCount: 0,
			commits: [],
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
			title: `Sub-issue #${number}`,
			updatedAt: new Date(now - 5 * 60_000).toISOString(),
			url,
		},
	];
}
