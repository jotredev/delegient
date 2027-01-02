// A stateful stand-in for the daemon's Planning routes. It lives beside
// installFakeAgent: that one owns the sidebar and the Board, this one the chats,
// ideas, issues and the orchestrators that launching an idea creates. No issue
// tracker is ever reached.
import type { Page, Route } from "@playwright/test";
import type { components } from "../../src/api/schema";

type Idea = components["schemas"]["PlanningIdea"];
type Chat = components["schemas"]["PlanningChat"];
type Question = components["schemas"]["PlanningQuestion"];

export const PLANNING_PROJECT = "fake-proj";
export const PLANNING_CHAT = "planning-chat-1";
export const PLANNING_ORCHESTRATOR = "fake-proj-orchestrator-2";
export const PLANNING_WORKERS = ["fake-proj-worker-a", "fake-proj-worker-b"];
export const PLANNING_REPO = "acme/fake-proj";

const now = "2026-12-30T12:00:00Z";

const question = (id: string, text: string, options: string[]): Question => ({
	id,
	text,
	options,
	answer: "",
	answeredAt: null,
	askedAt: now,
});

function idea(id: string, title: string, summary: string, questions: Question[] = []): Idea {
	return {
		id,
		projectId: PLANNING_PROJECT,
		chatSessionId: PLANNING_CHAT,
		chatTitle: "Plan the release",
		title,
		summary,
		author: "agent",
		complete: questions.length === 0,
		status: questions.length ? "needs_you" : "ready",
		pendingQuestions: questions.length,
		questions,
		issue: null,
		launches: [],
		progress: null,
		doneAt: null,
		createdAt: now,
		updatedAt: now,
		version: 1,
	};
}

// The document's title is part of what the agent writes, not added by the app.
export function ideaBody(title: string, summary: string): string {
	return `# ${title}\n\n## What it is\n\n${summary}\n\n## Why\n\nPeople asked for ${title.toLowerCase()}.\n\n## Still to decide\n`;
}

export function ideaDocument(item: Idea): string {
	const pending = item.questions.filter((entry) => !entry.answeredAt).map((entry) => `- ${entry.text}`);
	return `${ideaBody(item.title, item.summary)}${pending.length ? `\n${pending.join("\n")}\n` : ""}`;
}

export type FakePlanning = {
	/** Ideas in the person's order, as the daemon keeps them. */
	ideas: Idea[];
	chats: Chat[];
	/** Every write the app sent, as "METHOD path" and its body. */
	writes: Array<{ request: string; body: unknown }>;
};

/** What the planning chat saves once its first message arrives. */
function agentIdeas(): Idea[] {
	return [
		idea("idea-dark", "Dark mode", "A dark theme for the whole app."),
		idea("idea-export", "Export to CSV", "Download the table as a file.", [
			question("q-scope", "Which rows should the export include?", ["Only filtered rows", "Every row"]),
		]),
		idea("idea-search", "Faster search", "Search answers while typing."),
	];
}

/** The orchestrator and workers the app's sidebar should show for this state. */
function sessions(state: "none" | "launched") {
	if (state === "none") return [];
	const base = {
		workspaceId: PLANNING_PROJECT,
		workspaceName: PLANNING_PROJECT,
		provider: "claude-code",
		mode: "tui",
		status: "working",
		kanbanColumn: "building",
		createdAt: now,
		updatedAt: now,
		activity: { state: "active", lastActivityAt: now },
		prs: [],
	};
	return [
		{ ...base, id: PLANNING_ORCHESTRATOR, kind: "orchestrator", title: "Dark mode", branch: "orchestrator/2" },
		...PLANNING_WORKERS.map((id, index) => ({
			...base,
			id,
			kind: "worker",
			title: `Worker ${index + 1}`,
			branch: `session/${id}`,
			orchestratorSessionId: PLANNING_ORCHESTRATOR,
		})),
	];
}

/** Must run after installFakeAgent: it extends the bridge and snapshot it installs. */
export async function installFakePlanning(page: Page): Promise<FakePlanning> {
	const planning: FakePlanning = { ideas: [], chats: [], writes: [] };

	await page.addInitScript(() => {
		const scope = window as unknown as {
			ao: Record<string, unknown>;
			__aoFakeAgent: { snapshot: () => Array<{ sessions: unknown[] }> };
			__planningDocuments: unknown[];
		};
		scope.__planningDocuments = [];
		scope.ao.planningDocument = async (request: unknown) => {
			scope.__planningDocuments.push(request);
			return { done: true };
		};
		const snapshot = scope.__aoFakeAgent.snapshot;
		scope.__aoFakeAgent.snapshot = () => {
			const workspaces = snapshot();
			workspaces[0].sessions.push(...JSON.parse(sessionStorage.getItem("planning.sessions") ?? "[]"));
			return workspaces;
		};
	});

	const setSessions = (state: "none" | "launched") =>
		page.evaluate((list) => {
			sessionStorage.setItem("planning.sessions", JSON.stringify(list));
			// Like the daemon, announce a session change so the app reads again.
			(window as unknown as { __aoFakeAgent: { setStatus: (id: string, status: string) => void } }).__aoFakeAgent.setStatus(
				"fake-proj-orchestrator",
				"working",
			);
		}, sessions(state));

	const find = (id: string) => planning.ideas.find((item) => item.id === id);
	const detail = (item: Idea) => ({ ...item, body: ideaBody(item.title, item.summary), document: ideaDocument(item) });
	const json = (route: Route, body: unknown) => route.fulfill({ json: body as object });
	const record = (route: Route) => {
		const request = route.request();
		if (request.method() === "GET") return;
		planning.writes.push({
			request: `${request.method()} ${new URL(request.url()).pathname}`,
			body: request.postData() ? request.postDataJSON() : undefined,
		});
	};

	await page.route(`**/api/v1/projects/${PLANNING_PROJECT}/planning/**`, async (route) => {
		record(route);
		const path = new URL(route.request().url()).pathname.split("/planning/")[1];
		const post = route.request().method() === "POST";
		if (path === "chats" && !post) return json(route, { chats: planning.chats });
		if (path === "chats") {
			const chat: Chat = {
				sessionId: PLANNING_CHAT,
				projectId: PLANNING_PROJECT,
				title: "Plan the release",
				harness: "claude-code",
				status: "idle",
				awaitingAnswer: false,
				closed: false,
				implemented: false,
				ideaCount: 3,
				createdAt: now,
				updatedAt: now,
			};
			planning.chats = [chat];
			planning.ideas = agentIdeas();
			return json(route, { chat });
		}
		if (path === "ideas") return json(route, { ideas: planning.ideas });
		if (path === "issues") {
			const { ideaIds, preview } = route.request().postDataJSON() as { ideaIds: string[]; preview?: boolean };
			const results = ideaIds.map((ideaId) => {
				const item = find(ideaId)!;
				if (!preview) {
					const number = 41 + planning.ideas.filter((other) => other.issue).length;
					item.issue = { provider: "github", repo: PLANNING_REPO, number, closedAt: null, url: "" };
				}
				return { ideaId, title: item.title, ...(item.issue ? {} : { fingerprint: `fp-${ideaId}` }), ...(item.issue ? { issue: item.issue } : {}) };
			});
			return json(route, { provider: "github", repo: PLANNING_REPO, results });
		}
		if (path === "launch") {
			const { ideaIds, target } = route.request().postDataJSON() as { ideaIds: string[]; target: "orchestrator" };
			const item = find(ideaIds[0])!;
			item.status = "running";
			item.launches = [
				{ id: `launch-${item.id}`, target, sessionId: PLANNING_ORCHESTRATOR, createdAt: now, integratedAt: null },
			];
			await setSessions("launched");
			return json(route, { target, sessionId: PLANNING_ORCHESTRATOR });
		}
		return route.fulfill({ status: 404, json: { error: { code: "NOT_FOUND", message: path } } });
	});

	await page.route("**/api/v1/planning/ideas/**", async (route) => {
		record(route);
		const [ideaId, action, questionId] = new URL(route.request().url()).pathname.split("/planning/ideas/")[1].split("/");
		const item = find(ideaId);
		if (!item) return route.fulfill({ status: 404, json: { error: { code: "NOT_FOUND", message: ideaId } } });
		if (!action) return json(route, { idea: detail(item) });
		if (action === "versions") {
			const version = { version: 1, title: item.title, summary: item.summary, body: ideaBody(item.title, item.summary) };
			return json(route, { versions: [{ ...version, author: "agent", createdAt: now }] });
		}
		if (action === "position") {
			const { beforeIdeaId, afterIdeaId } = route.request().postDataJSON() as {
				beforeIdeaId?: string;
				afterIdeaId?: string;
			};
			planning.ideas = planning.ideas.filter((other) => other.id !== ideaId);
			const anchor = planning.ideas.findIndex((other) => other.id === (afterIdeaId ?? beforeIdeaId));
			planning.ideas.splice(afterIdeaId ? anchor + 1 : anchor, 0, item);
			return json(route, {});
		}
		if (action === "questions" && questionId) {
			const asked = item.questions.find((entry) => entry.id === questionId)!;
			asked.answer = (route.request().postDataJSON() as { answer: string }).answer;
			asked.answeredAt = now;
			item.pendingQuestions = 0;
			item.status = "ready";
			item.complete = true;
			return json(route, { idea: detail(item) });
		}
		return route.fulfill({ status: 404, json: { error: { code: "NOT_FOUND", message: action } } });
	});

	await page.route(`**/api/v1/sessions/${PLANNING_CHAT}{,/**}`, async (route) => {
		record(route);
		const path = new URL(route.request().url()).pathname;
		if (path.endsWith(PLANNING_CHAT)) {
			return json(route, {
				session: {
					id: PLANNING_CHAT,
					projectId: PLANNING_PROJECT,
					kind: "planner",
					harness: "claude-code",
					mode: "chat",
					displayName: "Plan the release",
					status: "idle",
					isTerminated: false,
					kanbanColumn: "building",
					activity: { state: "idle", lastActivityAt: now },
					createdAt: now,
					updatedAt: now,
					prs: [],
				},
			});
		}
		if (path.endsWith("/conversation")) {
			const message = { kind: "message", turnId: "turn-1", revision: 0, streaming: false, createdAt: now };
			return json(route, {
				conversationId: "conversation-planning",
				sessionId: PLANNING_CHAT,
				harness: "claude-code",
				mode: "chat",
				controller: "ready",
				settings: {},
				oldestSequence: 1,
				latestSequence: 2,
				hasMoreBefore: false,
				turns: [{ id: "turn-1", state: "completed", requestedAt: now, startedAt: now, completedAt: now }],
				messages: [
					{ ...message, id: "m1", sequence: 1, role: "user", origin: "human", text: "I want three improvements." },
					{ ...message, id: "m2", sequence: 2, role: "assistant", origin: "agent", text: "I saved three ideas." },
				],
				activities: [],
			});
		}
		if (path.endsWith("/conversation/models")) return json(route, { models: [], selected: {} });
		if (path.endsWith("/conversation/skills")) return json(route, { skills: [] });
		if (path.endsWith("/workspace/files")) return json(route, { files: [], truncated: false });
		return route.fulfill({ status: 404, json: { error: { code: "NOT_FOUND", message: path } } });
	});

	await page.route(`**/api/v1/sessions/${PLANNING_ORCHESTRATOR}/deletion`, async (route) => {
		record(route);
		if (route.request().method() === "GET") {
			return json(route, {
				workers: PLANNING_WORKERS.length,
				keptHistories: [],
				pending: [
					{ key: "working:a", cause: "working", sessionId: PLANNING_WORKERS[0], name: "Worker 1" },
					{
						key: "unmerged:b",
						cause: "unmerged",
						sessionId: PLANNING_WORKERS[1],
						name: "Worker 2",
						detail: `session/${PLANNING_WORKERS[1]}`,
					},
				],
			});
		}
		for (const item of planning.ideas) {
			if (item.status === "running") item.status = "ready";
		}
		await setSessions("none");
		return json(route, { ok: true, sessionId: PLANNING_ORCHESTRATOR, keptBranches: [] });
	});

	return planning;
}
