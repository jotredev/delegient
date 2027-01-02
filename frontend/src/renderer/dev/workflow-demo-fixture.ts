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
import { DEMO_PLAN_STARTED_MINUTES_AGO, demoNodeMetrics, demoPlanTotals } from "./workflow-demo-panels";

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
	reviewer?: { state: Reviewer["state"]; agent: string; rounds?: Round["verdict"][]; failure?: { attempts: number; reason: NonNullable<Reviewer["lastFailure"]>["reason"]; minutesAgo: number; denied?: { count: number; commands: string[] } } } | null;
	pr?: number;
	/** Replaces the status derived from `state`. */
	displayStatus?: string;
	/** A report the orchestrator has not answered yet (the pill keeps the derived status: an active worker still reads «Working»). */
	pendingReport?: { state: "needs_input" | "stuck"; note: string };
};

/** The status the daemon derives for a worker with a session; nodes without one carry none. */
const DEMO_DISPLAY_STATUS: Record<NodeState, string> = {
	waiting_deps: "",
	queued: "",
	working: "Working",
	waiting_ci: "Checking",
	in_review: "Reviewing",
	fixing: "Addressing comments",
	waiting_human: "Needs input",
	ready_to_integrate: "Mergeable",
	integrated: "",
	done: "",
	failed: "Exited",
	terminated: "",
};

const demoReviewerStatus = (state: Reviewer["state"], hasPr: boolean): Reviewer["status"] =>
	state === "waiting_pr" ? (hasPr ? "scheduled" : "no_pr") : state;

const nodeId = (n: number) => `node-${n}`;

type RuleCheck = Round["ruleChecks"][number];

/** The project rules the demo reviewer checks, one by one, with the file each comes from. */
const DEMO_RULES: Array<Pick<RuleCheck, "id" | "text" | "source" | "sourceLine">> = [
	{ id: "rule-tests", source: "AGENTS.md", sourceLine: 12, text: "Cada cambio incluye sus tests" },
	{ id: "rule-attribution", source: "AGENTS.md", sourceLine: 27, text: "Sin atribución de IA en commits ni en el PR" },
	{ id: "rule-secrets", source: "AGENTS.md", sourceLine: 41, text: "Ningún secreto se guarda en texto plano" },
	{ id: "rule-i18n", source: "CLAUDE.md", sourceLine: 9, text: "Todo texto visible pasa por el sistema de traducciones" },
];

const ROUND_TEXT: Record<string, string> = {
	approved: "Los endpoints cumplen el contrato de los dos proveedores y los errores de OAuth tienen un mensaje claro. Los tests cubren el camino feliz y el rechazo del código.",
	changes_requested: "El token de la sesión se escribe en disco en texto plano.\n\n- Guárdalo en el llavero del sistema.\n- Añade un test de renovación con el reloj adelantado.",
};

/** One review round. A round that asked for changes fails the secrets rule; an approving round meets all of them. */
function round(index: number, verdict: Round["verdict"], now: number): Round {
	return {
		body: ROUND_TEXT[verdict] ?? "",
		commit: ["9b21d4e", "a1f3c9e", "c90a4f2"][index] ?? "0000000",
		createdAt: new Date(now - (3 - index) * 3_600_000 / 2).toISOString(),
		reviewerHarness: "codex",
		reviewerModel: "gpt-5-codex",
		round: index + 1,
		ruleChecks:
			verdict === ""
				? DEMO_RULES.map((rule) => ({ ...rule, kind: "project" as const, status: "pending" as const }))
				: DEMO_RULES.map((rule) => ({ ...rule, kind: "project" as const, status: verdict === "changes_requested" && rule.id === "rule-secrets" ? ("failed" as const) : ("passed" as const) })),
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

/** The brief the orchestrator reported for each demo worker (#44 has none: it was not written by sections). */
function demoBrief(number: number): Brief | undefined {
	switch (number) {
		case 41: return {
			body: "Crear los endpoints que inician el inicio de sesión con Google y GitHub y reciben la vuelta del proveedor, para que la app pueda autenticar al usuario.",
			context: "Es la primera pieza del issue #40: #43 usará estos endpoints.",
			criteria: [
				{ howChecked: "Tests de contrato contra los dos proveedores", status: "met", text: "Los dos proveedores devuelven un usuario válido" },
				{ howChecked: "Test unitario de la traducción de errores", status: "met", text: "Los errores de OAuth tienen un mensaje claro" },
				{ howChecked: "El revisor lo confirmó", status: "met", text: "Incluye sus propios tests" },
			],
			delivery: ["Rama: parte de feat/40-login-social", "PR contra feat/40-login-social, no contra main", "No integra nada"],
			goal: "Crear los endpoints que inician el inicio de sesión con Google y GitHub y reciben la vuelta del proveedor.",
			mayTouch: ["backend/internal/auth/oauth.go (nuevo)", "`backend/internal/httpd/controllers/auth.go`"],
			mustNotTouch: ["Cualquier archivo del frontend: la interfaz es de #42"],
			plannedFiles: ["backend/internal/auth/oauth.go", "backend/internal/httpd/controllers/auth.go"],
		};
		case 42: return {
			body: "Construir la pantalla de inicio de sesión con los botones de Google y GitHub, con sus estados de carga y de error.",
			context: "Usa los endpoints de #41 cuando estén; mientras tanto, un cliente falso.",
			criteria: [
				{ howChecked: "Revisión contra DESIGN.md", status: "pending", text: "Botones según DESIGN.md" },
				{ howChecked: "Test de paridad de traducciones", status: "", text: "Textos por el sistema de traducciones" },
				{ howChecked: "Lo comprobará el revisor cuando haya PR", status: "", text: "Incluye sus propios tests" },
			],
			delivery: ["Rama: parte de feat/40-login-social", "PR contra feat/40-login-social, no contra main", "No integra nada"],
			goal: "Construir la pantalla de inicio de sesión con los botones de Google y GitHub y sus estados de carga y error.",
			mayTouch: ["frontend/src/renderer/components/SignIn.tsx", "frontend/src/renderer/i18n/es.json"],
			mustNotTouch: ["Todo el backend: es de #41 y #43"],
			plannedFiles: ["frontend/src/renderer/components/SignIn.tsx"],
		};
		case 43: return {
			body: "Guardar la sesión del usuario de forma segura y renovar el token antes de que caduque, para que nadie tenga que volver a iniciar sesión cada hora.",
			context: "#41 ya está integrado: expone /auth/callback y el tipo Session en backend/internal/auth/oauth.go. Úsalos; no los cambies.",
			criteria: [
				{ howChecked: "Test unitario con el reloj adelantado", status: "met", text: "El token se renueva 5 minutos antes de caducar" },
				{ howChecked: "Regla del revisor: ningún secreto en texto plano", status: "unmet", text: "El token guardado no se puede leer como texto plano" },
				{ howChecked: "go test ./internal/auth/...", status: "pending", text: "Cerrar sesión borra el token guardado" },
			],
			delivery: ["Rama: parte de feat/40-login-social", "PR contra feat/40-login-social, no contra main", "No integra nada"],
			goal: "Guardar la sesión de forma segura y renovar el token 5 minutos antes de que caduque.",
			mayTouch: ["backend/internal/auth/refresh.go (nuevo)", "`backend/internal/auth/session_store.go`", "frontend/src/renderer/lib/auth.ts"],
			mustNotTouch: ["La pantalla de inicio de sesión: es de #42", "backend/internal/auth/oauth.go: es de #41"],
			plannedFiles: ["backend/internal/auth/refresh.go", "backend/internal/auth/session_store.go", "frontend/src/renderer/lib/auth.ts"],
		};
		default: return undefined;
	}
}

function buildNodes(specs: Spec[], now: number): Node[] {
	const stateOf = new Map(specs.map((s) => [s.number, s.state]));
	// A plan nobody has started yet has no time or usage to show.
	const started = specs.some((spec) => spec.state !== "queued" && spec.state !== "waiting_deps");
	return specs.map((spec, position) => {
		const reviewer: Reviewer | null = spec.reviewer
			? {
					agent: spec.reviewer.agent,
					reviewId: `review-${spec.number}`,
					rounds: (spec.reviewer.rounds ?? []).map((verdict, i) => ({ ...round(i, verdict, now), ...(spec.number === 43 ? { threadIds: ["thread-1", "thread-2"] } : {}) })),
					ruleChecksAvailable: true,
					correctionLimit: 3,
					correctionRound: 0,
					failedAttempts: spec.reviewer.failure?.attempts ?? 0,
					...(spec.reviewer.failure ? { lastFailure: { reason: spec.reviewer.failure.reason, at: new Date(now - spec.reviewer.failure.minutesAgo * 60_000).toISOString(), ...(spec.reviewer.failure.denied ? { deniedCommandCount: spec.reviewer.failure.denied.count, deniedCommands: spec.reviewer.failure.denied.commands } : {}) } } : {}),
					state: spec.reviewer.state,
					status: spec.reviewer.failure ? "failed" : demoReviewerStatus(spec.reviewer.state, spec.pr !== undefined),
				}
			: null;
		const hasPr = spec.pr !== undefined;
		const git = spec.state === "waiting_deps" || spec.state === "queued" ? undefined : demoGit(spec.number, now);
		const brief = demoBrief(spec.number);
		const metrics = started ? demoNodeMetrics(spec.number, spec.state, now) : null;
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
			displayStatus: spec.displayStatus ?? DEMO_DISPLAY_STATUS[spec.state],
			effort: "medium",
			estimateSeconds: metrics?.estimateSeconds ?? null,
			id: nodeId(spec.number),
			kind: spec.kind ?? "worker",
			model: "",
			...(spec.pendingReport ? { pendingReport: { ...spec.pendingReport, createdAt: new Date(now - 4 * 60_000).toISOString() } } : {}),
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
			timing: metrics?.timing ?? { elapsedSeconds: 480, overrun: false, reworkSeconds: 0, waitSeconds: 0, workSeconds: 480 },
			usage: metrics?.usage ?? usage,
			workerSessionId: spec.state === "waiting_deps" || spec.state === "queued" ? null : `worker-${spec.number}`,
		};
	});
}

/** The review of the final PR, the only one the map draws: nobody has asked for it until the PR is merged here. */
function finalReview(finalPr: FinalPr | null, now: number): Reviewer {
	const approved = finalPr?.state === "merged";
	return {
		agent: approved ? "codex" : "",
		correctionLimit: 3,
		correctionRound: 0,
		failedAttempts: 0,
		reviewId: approved ? "review-final" : "",
		rounds: approved ? [round(0, "changes_requested", now), round(1, "approved", now)] : [],
		ruleChecksAvailable: approved,
		state: approved ? "approved" : "waiting_pr",
		status: approved ? "approved" : "no_pr",
	};
}

function plan(
	sessionId: string,
	now: number,
	status: WorkflowPlan["status"],
	nodes: Node[],
	finalPr: FinalPr | null,
	scenario: WorkflowDemoScenario,
): WorkflowPlan {
	return {
		defaultBranch: "main",
		estimateSeconds: null,
		finalPr,
		finalReview: finalReview(finalPr, now),
		finishedAt: status === "integrated" ? new Date(now - 60_000).toISOString() : null,
		id: `demo-plan-${sessionId}`,
		issue: {
			branch: ISSUE_BRANCH,
			number: 40,
			sync: status === "integrated" ? { behindDefault: 0, lastSyncedAt: new Date(now - 90 * 60_000).toISOString() } : { behindDefault: 3, lastSyncedAt: null },
			title: "Inicio de sesión con Google y GitHub",
			url: "https://github.com/acme/app/issues/40",
		},
		nodes,
		orchestratorSessionId: sessionId,
		autoReview: true,
		autoMerge: false,
		orchestratorWaiting: false,
		projectId: "demo-project",
		serverNow: new Date(now).toISOString(),
		startedAt: status === "planning" ? null : new Date(now - DEMO_PLAN_STARTED_MINUTES_AGO * 60_000).toISOString(),
		status,
		totals: demoPlanTotals(scenario, now),
		updatedAt: new Date(now).toISOString(),
	};
}

/** The final pull request: with only #41 in, three files and its CI on the issue branch already green. */
const finalPr = (state: FinalPr["state"], now: number): FinalPr => {
	const merged = state === "merged";
	const url = "https://github.com/acme/app/pull/55";
	return {
		changes: merged ? { additions: 1184, deletions: 96, files: 14 } : { additions: 312, deletions: 9, files: 3 },
		checks: ["backend-tests", "frontend-typecheck", "lint", "build"].map((name) => ({ commit: "53df4c0", conclusion: "success", name, status: "passed" as const, url: `${url}/checks` })),
		ci: "passing",
		mergeability: merged ? "merged" : "mergeable",
		number: 55,
		openedAt: new Date(now - (DEMO_PLAN_STARTED_MINUTES_AGO - 2) * 60_000).toISOString(),
		reviewDecision: merged ? "approved" : "",
		state,
		url,
	};
};

const LONG_TITLES = [
	"Endpoints OAuth en el daemon con un título deliberadamente largo que tiene que partirse en varias líneas",
	"Botones de inicio de sesión con estados de carga y de error para cada proveedor",
	"Guardar la sesión en el llavero del sistema y refrescar el token antes de que caduque",
	"Vincular la cuenta cuando el correo ya existe con otro proveedor",
	"Cerrar sesión en todos los dispositivos y revocar cada token guardado en el servidor",
	"Límite de peticiones y protección contra abusos en los endpoints de vuelta",
	"Registro de auditoría de cada inicio de sesión, cierre de sesión e intento fallido",
	"Página de ajustes para conectar y desconectar proveedores",
	"Paso de bienvenida que explica qué puede ver cada proveedor",
	"Eventos de telemetría de todo el embudo de inicio de sesión sin datos personales",
	"Documentación de la configuración de proveedores y del desarrollo local",
	"Tests de extremo a extremo del flujo completo de inicio de sesión",
];

export function workflowDemoPlan(
	scenario: WorkflowDemoScenario,
	sessionId: string,
	/** `failedReviewer` adds #45, a sub-issue whose reviewer gave up, to `midflight`; the dev app asks for it. */
	{ failedReviewer = false }: { failedReviewer?: boolean } = {},
): WorkflowPlan {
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
						{ number: 41, title: "Endpoints OAuth en el daemon", state: "queued", reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 42, title: "Botones de inicio de sesión", state: "queued", reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 43, title: "Guardar sesión y refrescar token", state: "waiting_deps", dependsOn: [41], reviewer: { state: "waiting_pr", agent: "" } },
						{ number: 44, title: "Tests de extremo a extremo", state: "waiting_deps", kind: "e2e", dependsOn: [41, 42, 43], reviewer: null },
					],
					now,
				),
				null,
				"created",
			);
		case "midflight":
			return plan(
				sessionId,
				now,
				"running",
				buildNodes(
					[
						{ number: 41, title: "Endpoints OAuth en el daemon", state: "integrated", pr: 56, reviewer: { state: "approved", agent: codex, rounds: ["approved"] } },
						{ number: 42, title: "Botones de inicio de sesión", state: "working", agent: codex, reviewer: { state: "waiting_pr", agent: "" } },
						{
							number: 43,
							title: "Guardar sesión y refrescar token",
							state: "fixing",
							dependsOn: [41],
							pr: 58,
							reviewer: { state: "changes_requested", agent: codex, rounds: ["changes_requested"] },
						},
						{ number: 44, title: "Tests de extremo a extremo", state: "waiting_deps", kind: "e2e", dependsOn: [41, 42, 43], reviewer: null },
						...(failedReviewer
							? [
									{
										number: 45,
										title: "Cerrar sesión desde el menú",
										state: "in_review" as const,
										pr: 59,
										displayStatus: "Review failed",
										reviewer: { state: "waiting_pr" as const, agent: codex, failure: { attempts: 9, reason: "turn_ended_without_submit" as const, minutesAgo: 12, denied: { count: 14, commands: ["git diff", "git log", "git show", "gh pr view", "gh pr diff", "gh pr checks", "delegient review", "WebFetch", "rg", "cat", "sed", "other"] } } },
									},
								]
							: []),
					],
					now,
				),
				finalPr("draft", now),
				"midflight",
			);
		case "done":
			return plan(
				sessionId,
				now,
				"integrated",
				buildNodes(
					[
						{ number: 41, title: "Endpoints OAuth en el daemon", state: "integrated", pr: 56, reviewer: { state: "approved", agent: codex, rounds: ["approved"] } },
						{ number: 42, title: "Botones de inicio de sesión", state: "integrated", pr: 57, agent: codex, reviewer: { state: "approved", agent: "claude-code", rounds: ["approved"] } },
						{ number: 43, title: "Guardar sesión y refrescar token", state: "integrated", dependsOn: [41], pr: 58, reviewer: { state: "approved", agent: codex, rounds: ["changes_requested", "approved"] } },
						{ number: 44, title: "Tests de extremo a extremo", state: "integrated", kind: "e2e", dependsOn: [41, 42, 43], pr: 59, reviewer: null },
					],
					now,
				),
				finalPr("merged", now),
				"done",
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
			return plan(sessionId, now, "running", buildNodes(specs, now), finalPr("draft", now), "long");
		}
	}
}
