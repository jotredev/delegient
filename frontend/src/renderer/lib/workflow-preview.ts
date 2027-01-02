import type { WorkflowNode, WorkflowPlan, WorkflowReviewer } from "./workflow-graph";

/** The five workflow settings the preview draws. `0` is unlimited in both limits. */
export type PreviewSettings = {
	workers: number;
	join: boolean;
	autoReview: boolean;
	rounds: number;
	autoMerge: boolean;
};

export type PreviewStep = "create" | "workers" | "join" | "review" | "fix" | "integrate";

export type PreviewScene = { step: PreviewStep; ms: number; plan: WorkflowPlan; working: number };

/** The sample's words, translated by the caller. */
export type PreviewLabels = {
	issueTitle: string;
	singleTitle: string;
	fixTitle: string;
	partTitle: (index: number) => string;
};

/** How many workers the sample draws for "unlimited". */
export const PREVIEW_UNLIMITED_PARTS = 12;
export const previewParts = (workers: number) => (workers === 0 ? PREVIEW_UNLIMITED_PARTS : workers);

const ISSUE = 120;
/** Sample check names: CI job names are not translated. */
const CHECKS = ["lint", "build", "test"];
const FINAL_PR = 180;
const ISSUE_BRANCH = "feat/120";

type NodeShow = Pick<WorkflowNode, "state" | "displayStatus">;
const QUEUED: NodeShow = { state: "queued", displayStatus: "" };
const WORKING: NodeShow = { state: "working", displayStatus: "Working" };
const READY: NodeShow = { state: "ready_to_integrate", displayStatus: "" };
const JOINED: NodeShow = { state: "integrated", displayStatus: "" };
const DONE: NodeShow = { state: "done", displayStatus: "" };
const FIXING: NodeShow = { state: "fixing", displayStatus: "Addressing comments" };

type Review = { status: WorkflowReviewer["status"]; verdicts: Array<"" | "approved" | "changes_requested"> };
const NOT_ASKED: Review = { status: "no_pr", verdicts: [] };

type Frame = {
	step: PreviewStep;
	ms: number;
	status: WorkflowPlan["status"];
	parts: NodeShow;
	review?: Review;
	/** The card that fixes the review's errors, when the sample has more than one worker. */
	fix?: NodeShow;
	finalPr?: "open" | "merged";
	/** How many of the sample checks have passed; the next one runs. All of them when absent. */
	checksPassed?: number;
	needsYou?: boolean;
};

function frames({ workers, join, autoReview, autoMerge }: PreviewSettings): Frame[] {
	const single = previewParts(workers) === 1;
	const done = single ? DONE : JOINED;
	const out: Frame[] = [
		{ step: "create", ms: 2000, status: "planning", parts: QUEUED },
		{ step: "workers", ms: 3600, status: "running", parts: WORKING },
	];
	// With the joining off, the parts wait for the person until the review is under way.
	const parts = single || join ? done : READY;
	if (!single) {
		out.push({ step: "join", ms: join ? 1600 : 2600, status: "running", parts: READY });
		if (join) out.push({ step: "join", ms: 1600, status: "running", parts: JOINED });
	}
	const ready: Frame = { step: "review", ms: 2400, status: "running", parts, finalPr: "open", checksPassed: 1, needsYou: true };
	if (!autoReview) out.push(ready);
	const asked: Review = { status: "changes_requested", verdicts: ["changes_requested"] };
	const again: Review = { status: "reviewing", verdicts: ["changes_requested", ""] };
	const approved: Review = { status: "approved", verdicts: ["changes_requested", "approved"] };
	const after = { status: "running", parts: done, finalPr: "open" } as const;
	out.push(
		{ step: "review", ms: 2600, ...after, parts, review: { status: "reviewing", verdicts: [""] }, checksPassed: 0 },
		{ step: "fix", ms: 1900, ...after, review: asked, fix: QUEUED, checksPassed: 2 },
		{ step: "fix", ms: 2800, ...after, parts: single ? FIXING : done, review: asked, fix: WORKING, checksPassed: 3 },
		{ step: "fix", ms: 2200, ...after, review: again, fix: done, checksPassed: 1 },
		{ step: "fix", ms: 1500, ...after, review: approved, fix: done, checksPassed: 2 },
		{ step: "integrate", ms: autoMerge ? 1900 : 3000, ...after, status: "ready", review: approved, fix: done, needsYou: !autoMerge },
		{ step: "integrate", ms: 2800, status: "integrated", parts: done, review: approved, fix: done, finalPr: "merged" },
	);
	return out;
}

/** The sample issue at each step of the flow the settings describe, in order. */
export function previewScenes(settings: PreviewSettings, labels: PreviewLabels, now: number): PreviewScene[] {
	const count = previewParts(settings.workers);
	const at = (secondsAgo: number) => new Date(now - secondsAgo * 1000).toISOString();
	const node = (index: number, title: string, show: NodeShow): WorkflowNode => {
		const number = ISSUE + 1 + index;
		const opened = show.state !== "queued" && show.state !== "working";
		return {
			id: `preview-${index}`,
			kind: "worker",
			position: index,
			subIssue: { number, title, url: "" },
			branch: `${ISSUE_BRANCH}/${number}`,
			dependencies: [],
			dependsOn: [],
			agent: "",
			model: "",
			effort: "",
			...show,
			stateSince: at(240),
			estimateSeconds: null,
			workerSessionId: null,
			reviewer: null,
			pr: opened
				? {
						number: ISSUE + count + 2 + index,
						state: show.state === "integrated" ? "merged" : "open",
						ci: "passing",
						mergeability: "mergeable",
						reviewDecision: "",
						targetBranch: ISSUE_BRANCH,
						url: "",
						integrable: { approved: false, checksRan: true, ci: true, noConflicts: true },
					}
				: null,
			timing: { elapsedSeconds: 240, overrun: false, reworkSeconds: 0, waitSeconds: 0, workSeconds: 240 },
			usage: { costKind: "none" },
		} as unknown as WorkflowNode;
	};
	const reviewer = (review: Review): WorkflowReviewer => {
		const corrected = review.verdicts.includes("changes_requested");
		return {
			reviewId: "preview-review",
			agent: "",
			status: review.status,
			state: review.status === "approved" ? "approved" : review.status === "changes_requested" ? "changes_requested" : "reviewing",
			rounds: review.verdicts.map((verdict, i) => ({
				runId: `preview-run-${i}`,
				round: i + 1,
				commit: i === 0 ? "4f1c2a9" : "9b7e0d3",
				verdict,
				status: verdict ? "complete" : "running",
				body: "",
				createdAt: at(120),
				ruleChecks: [],
			})) as WorkflowReviewer["rounds"],
			ruleChecksAvailable: false,
			failedAttempts: 0,
			correctionRound: corrected ? 1 : 0,
			correctionLimit: settings.rounds,
		};
	};
	return frames(settings).map((frame) => {
		const parts = Array.from({ length: count }, (_, i) => node(i, count === 1 ? labels.singleTitle : labels.partTitle(i), frame.parts));
		if (count > 1 && frame.fix) parts.push(node(count, labels.fixTitle, frame.fix));
		return {
			step: frame.step,
			ms: frame.ms,
			working: parts.filter((part) => part.state === "working" || part.state === "fixing").length,
			plan: {
				id: "preview",
				projectId: "preview",
				orchestratorSessionId: "",
				status: frame.status,
				orchestratorWaiting: frame.needsYou === true,
				autoReview: settings.autoReview,
				autoMerge: settings.autoMerge,
				defaultBranch: "main",
				issue: { number: ISSUE, title: labels.issueTitle, branch: ISSUE_BRANCH, url: "" },
				nodes: parts,
				finalPr: frame.finalPr
					? {
							number: FINAL_PR,
							state: frame.finalPr,
							ci: (frame.checksPassed ?? CHECKS.length) < CHECKS.length ? "pending" : "passing",
							mergeability: "mergeable",
							reviewDecision: "",
							url: "",
							checks: CHECKS.map((name, i) => {
								const passed = frame.checksPassed ?? CHECKS.length;
								return { name, status: i < passed ? "passed" : i === passed ? "in_progress" : "queued", conclusion: "", url: "", commit: "" };
							}),
						}
					: null,
				finalReview: reviewer(frame.review ?? NOT_ASKED),
				estimateSeconds: null,
				startedAt: at(600),
				finishedAt: null,
				serverNow: at(0),
				updatedAt: at(0),
				totals: {
					agentWorkSeconds: 0,
					estimateSeconds: null,
					issueElapsedSeconds: 600,
					overrun: false,
					parallelFactor: 0,
					reworkSeconds: 0,
					waitSeconds: 0,
					usage: { costKind: "none" },
				},
			} as unknown as WorkflowPlan,
		};
	});
}
