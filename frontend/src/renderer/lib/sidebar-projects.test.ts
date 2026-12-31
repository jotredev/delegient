import { describe, expect, it } from "vitest";
import type { WorkspaceSession, WorkspaceSummary } from "../types/workspace";
import { arrangeSidebarProjects, buildSidebarSessionOrder, mergeVisibleOrder, projectMarker } from "./sidebar-order";

const session = (id: string, over: Partial<WorkspaceSession> = {}): WorkspaceSession => ({
	id,
	workspaceId: "w",
	workspaceName: "w",
	title: id,
	provider: "claude-code",
	kind: "worker",
	status: "idle",
	updatedAt: "2026-01-01T00:00:00Z",
	createdAt: "2026-01-01T00:00:00Z",
	prs: [],
	...over,
});
const project = (id: string, sessions: WorkspaceSession[] = [], over: Partial<WorkspaceSummary> = {}): WorkspaceSummary => ({
	id,
	name: id,
	path: `/${id}`,
	sessions,
	...over,
});
const ids = (list: readonly WorkspaceSummary[]) => list.map((item) => (item.hostId ? `${item.hostId}/${item.id}` : item.id));

const alpha = project("alpha", [session("a1", { status: "needs_input" })]);
const beta = project("beta", [session("b1", { isTerminated: true })]);
const gamma = project("gamma", [session("g1")]);
const all = [alpha, beta, gamma];

describe("arrangeSidebarProjects", () => {
	it("leaves out hidden projects and reports them", () => {
		const view = arrangeSidebarProjects({ projects: all, hiddenProjectKeys: ["beta"] });
		expect(ids(view.local.listed)).toEqual(["alpha", "gamma"]);
		expect(ids(view.local.all)).toEqual(["alpha", "beta", "gamma"]);
		expect(ids(view.hidden)).toEqual(["beta"]);
	});

	it("lists a project it has never been told about", () => {
		const view = arrangeSidebarProjects({ projects: [...all, project("new")], hiddenProjectKeys: ["beta"] });
		expect(ids(view.local.listed)).toContain("new");
	});

	it.each([
		["needsReply", { needsReply: true, activeOnly: false }, ["alpha"]],
		["activeOnly", { needsReply: false, activeOnly: true }, ["alpha", "gamma"]],
	])("applies the %s quick filter", (_name, filters, expected) => {
		expect(ids(arrangeSidebarProjects({ projects: all, filters }).local.listed)).toEqual(expected);
	});

	it("counts a waiting orchestrator and a waiting worker alike", () => {
		const lead = project("lead", [session("o", { kind: "orchestrator", activity: { state: "waiting_input", lastActivityAt: "" } })]);
		const view = arrangeSidebarProjects({ projects: [lead, gamma], filters: { needsReply: true, activeOnly: false } });
		expect(ids(view.local.listed)).toEqual(["lead"]);
	});

	it("always lists the open project, hidden or filtered", () => {
		const view = arrangeSidebarProjects({
			projects: all,
			hiddenProjectKeys: ["beta"],
			filters: { needsReply: true, activeOnly: true },
			openProjectKey: "beta",
		});
		expect(ids(view.local.listed)).toEqual(["alpha", "beta"]);
		expect(ids(view.hidden)).toEqual(["gamma"]);
	});

	it("keeps pinned projects on top in every order", () => {
		for (const sort of ["manual", "activity", "name"] as const) {
			const view = arrangeSidebarProjects({ projects: all, sort, pinnedProjectIds: ["gamma"] });
			expect(view.local.listed[0].id).toBe("gamma");
		}
	});

	it("sorts by name and gives the saved order back in manual", () => {
		const input = { projects: all, projectOrder: ["gamma", "alpha", "beta"] };
		expect(ids(arrangeSidebarProjects({ ...input, sort: "name" }).local.listed)).toEqual(["alpha", "beta", "gamma"]);
		expect(ids(arrangeSidebarProjects({ ...input, sort: "manual" }).local.listed)).toEqual(["gamma", "alpha", "beta"]);
	});

	it("sorts by real activity, not by other changes to a session", () => {
		const quiet = project("quiet", [session("q", { updatedAt: "2026-09-09T00:00:00Z" })]);
		const busy = project("busy", [session("u", { activity: { state: "active", lastActivityAt: "2026-03-01T00:00:00Z" } })]);
		const asked = project("asked", [session("m", { lastUserMessageAt: "2026-02-01T00:00:00Z" })]);
		const torndown = project("torndown", [session("x", { isTerminated: true, activity: { state: "exited", lastActivityAt: "2026-08-01T00:00:00Z" } })]);
		const view = arrangeSidebarProjects({ projects: [quiet, torndown, asked, busy], sort: "activity" });
		expect(ids(view.local.listed)).toEqual(["busy", "asked", "quiet", "torndown"]);
	});

	it("hides a remote project without hiding the local one with the same id", () => {
		const remote = [project("alpha", [], { hostId: "box" })];
		const view = arrangeSidebarProjects({ projects: all, remoteWorkspaces: remote, hiddenProjectKeys: ["remote:box:alpha"] });
		expect(ids(view.local.listed)).toContain("alpha");
		expect(view.remote.listed).toEqual([]);
		expect(ids(view.hidden)).toEqual(["box/alpha"]);
	});

	it("sorts remote projects within their computer only", () => {
		const remote = [
			project("z", [], { hostId: "one" }),
			project("b", [], { hostId: "one" }),
			project("a", [], { hostId: "two" }),
		];
		const view = arrangeSidebarProjects({ projects: [], remoteWorkspaces: remote, sort: "name" });
		expect(ids(view.remote.listed)).toEqual(["one/b", "one/z", "two/a"]);
	});
});

describe("mergeVisibleOrder", () => {
	it("keeps hidden ids in their slots", () => {
		expect(mergeVisibleOrder(["a", "hidden", "b", "c"], ["c", "a", "b"])).toEqual(["c", "hidden", "a", "b"]);
	});
});

describe("projectMarker", () => {
	it("puts a question above a red alert, and ignores ended sessions", () => {
		const red = session("r", { status: "ci_failed" });
		expect(projectMarker(project("p", [red]))).toBe("attention");
		expect(projectMarker(project("p", [red, session("q", { status: "needs_input" })]))).toBe("input");
		expect(projectMarker(project("p", [session("q", { status: "needs_input", isTerminated: true })]))).toBeNull();
	});
});

describe("buildSidebarSessionOrder", () => {
	it("walks only the listed projects, in the chosen order", () => {
		const projects = [
			project("b", [session("b1")], { kind: "cloud" }),
			project("a", [session("a1")], { kind: "cloud" }),
			project("c", [session("c1")], { kind: "cloud" }),
		];
		const order = buildSidebarSessionOrder({ workspaces: projects, sort: "name", hiddenProjectKeys: ["c"] });
		expect(order.map((entry) => entry.sessionId)).toEqual(["a1", "b1"]);
	});
});
