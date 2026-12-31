import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { AoError } from "../../../../../packages/shared/telemetry/ao-error";
import type { components } from "../../../api/schema";
import { apiClient } from "../../lib/api-client";
import { apiErrorException } from "../../lib/api-error-exception";
import { planningChatsQueryRoot, planningQueryRoot } from "../../lib/planning-query";

export type PlanningChat = components["schemas"]["PlanningChat"];
export type PlanningIdea = components["schemas"]["PlanningIdea"];
export type PlanningIdeaDetail = components["schemas"]["PlanningIdeaDetail"];
export type PlanningIdeaVersion = components["schemas"]["PlanningIdeaVersion"];
export type PlanningIssue = components["schemas"]["PlanningIssue"];
export type StartPlanningChatInput = components["schemas"]["StartPlanningChatRequest"];
export type CreatePlanningIdeaInput = components["schemas"]["CreatePlanningIdeaRequest"];
export type UpdatePlanningIdeaInput = components["schemas"]["UpdatePlanningIdeaRequest"];

function unwrap<T>({ data, error }: { data?: T; error?: unknown }): T {
	if (error) throw apiErrorException(error);
	if (!data) throw new AoError("PLANNING_EMPTY_RESPONSE", "Planning response was empty");
	return data;
}

export function planningChatsQueryOptions(projectId: string) {
	return {
		queryKey: [...planningChatsQueryRoot, projectId],
		queryFn: async () =>
			unwrap(await apiClient.GET("/api/v1/projects/{projectId}/planning/chats", { params: { path: { projectId } } })).chats,
	};
}

export function usePlanningChats(projectId: string, { enabled = true }: { enabled?: boolean } = {}) {
	return useQuery({ ...planningChatsQueryOptions(projectId), enabled });
}

const ideasKey = (projectId: string) => [...planningQueryRoot, "ideas", projectId];

export function planningIdeasQueryOptions(projectId: string) {
	return {
		queryKey: ideasKey(projectId),
		queryFn: async () =>
			unwrap(await apiClient.GET("/api/v1/projects/{projectId}/planning/ideas", { params: { path: { projectId } } })).ideas,
	};
}

export function usePlanningIdeas(projectId: string) {
	return useQuery(planningIdeasQueryOptions(projectId));
}

export function usePlanningIdea(ideaId: string) {
	return useQuery({
		queryKey: [...planningQueryRoot, "idea", ideaId],
		queryFn: async () =>
			unwrap(await apiClient.GET("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId } } })).idea,
	});
}

export function usePlanningIdeaVersions(ideaId: string) {
	return useQuery({
		queryKey: [...planningQueryRoot, "versions", ideaId],
		queryFn: async () =>
			unwrap(await apiClient.GET("/api/v1/planning/ideas/{ideaId}/versions", { params: { path: { ideaId } } })).versions,
	});
}

/** Every planning change also arrives as an event; this only avoids the wait. */
function useRefreshPlanning() {
	const client = useQueryClient();
	return () =>
		Promise.all([
			client.invalidateQueries({ queryKey: planningQueryRoot }),
			client.invalidateQueries({ queryKey: planningChatsQueryRoot }),
		]);
}

export function useStartPlanningChat(projectId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (body: StartPlanningChatInput) =>
			unwrap(await apiClient.POST("/api/v1/projects/{projectId}/planning/chats", { params: { path: { projectId } }, body })).chat,
		onSuccess: refresh,
	});
}

export function useCreatePlanningIdea(projectId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (body: CreatePlanningIdeaInput) =>
			unwrap(await apiClient.POST("/api/v1/projects/{projectId}/planning/ideas", { params: { path: { projectId } }, body })).idea,
		onSuccess: refresh,
	});
}

/** A stale `version` fails with code PLANNING_IDEA_CONFLICT and writes nothing. */
export function useUpdatePlanningIdea(ideaId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (body: UpdatePlanningIdeaInput) =>
			unwrap(await apiClient.PATCH("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId } }, body })).idea,
		onSettled: refresh,
	});
}

export function useDeletePlanningIdea() {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (ideaId: string) => {
			const { error } = await apiClient.DELETE("/api/v1/planning/ideas/{ideaId}", { params: { path: { ideaId } } });
			if (error) throw apiErrorException(error);
		},
		onSuccess: refresh,
	});
}

export function useSetPlanningIdeaDone(ideaId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (done: boolean) => {
			const init = { params: { path: { ideaId } } };
			return unwrap(
				done
					? await apiClient.POST("/api/v1/planning/ideas/{ideaId}/done", init)
					: await apiClient.DELETE("/api/v1/planning/ideas/{ideaId}/done", init),
			).idea;
		},
		onSuccess: refresh,
	});
}

export function useAnswerPlanningQuestion(ideaId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async ({ questionId, answer }: { questionId: string; answer: string }) =>
			unwrap(
				await apiClient.POST("/api/v1/planning/ideas/{ideaId}/questions/{questionId}/answer", {
					params: { path: { ideaId, questionId } },
					body: { answer },
				}),
			).idea,
		onSuccess: refresh,
	});
}

export function useAddPlanningQuestion(ideaId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (body: components["schemas"]["AddPlanningQuestionRequest"]) =>
			unwrap(await apiClient.POST("/api/v1/planning/ideas/{ideaId}/questions", { params: { path: { ideaId } }, body })).idea,
		onSuccess: refresh,
	});
}

export function useDeletePlanningQuestion(ideaId: string) {
	const refresh = useRefreshPlanning();
	return useMutation({
		mutationFn: async (questionId: string) =>
			unwrap(
				await apiClient.DELETE("/api/v1/planning/ideas/{ideaId}/questions/{questionId}", {
					params: { path: { ideaId, questionId } },
				}),
			).idea,
		onSuccess: refresh,
	});
}

/** One idea's new place in the priority order: right before or right after another. */
export type IdeaMove = { ideaId: string; beforeIdeaId?: string; afterIdeaId?: string };

function moveId(ids: string[], { ideaId, beforeIdeaId, afterIdeaId }: IdeaMove): string[] {
	const rest = ids.filter((id) => id !== ideaId);
	const anchor = rest.indexOf(afterIdeaId ?? beforeIdeaId ?? "");
	if (anchor < 0) return ids;
	rest.splice(afterIdeaId ? anchor + 1 : anchor, 0, ideaId);
	return rest;
}

/** Ideas the order does not know yet are new ones, which go at the end. */
export function inOrder(ideas: PlanningIdea[], order: string[]): PlanningIdea[] {
	const place = new Map(order.map((id, index) => [id, index]));
	const of = (idea: PlanningIdea) => place.get(idea.id) ?? order.length;
	return [...ideas].sort((a, b) => of(a) - of(b));
}

/**
 * The ideas in the person's order, and the way to change it. A move shows at
 * once and holds until every queued save has answered, so a read made halfway
 * through never puts a card back where it was. Saves go one after another.
 */
export function useIdeaOrder(projectId: string, ideas: PlanningIdea[], onError: () => void) {
	const client = useQueryClient();
	const [order, setOrder] = useState<string[] | null>(null);
	const latest = useRef<string[] | null>(null);
	const pending = useRef(0);
	const save = useMutation({
		scope: { id: `planning-order-${projectId}` },
		mutationFn: async ({ ideaId, ...body }: IdeaMove) => {
			const { error } = await apiClient.PUT("/api/v1/planning/ideas/{ideaId}/position", { params: { path: { ideaId } }, body });
			if (error) throw apiErrorException(error);
		},
		onError: () => {
			// The card goes back now; a move still queued is re-read below.
			latest.current = null;
			setOrder(null);
			onError();
		},
		onSettled: async (_data, error) => {
			pending.current -= 1;
			if (pending.current > 0) return;
			const saved = latest.current;
			await client.cancelQueries({ queryKey: ideasKey(projectId) });
			if (!error && saved) client.setQueryData<PlanningIdea[]>(ideasKey(projectId), (read) => read && inOrder(read, saved));
			await client.invalidateQueries({ queryKey: ideasKey(projectId) });
			if (pending.current > 0) return;
			latest.current = null;
			setOrder(null);
		},
	});
	const ordered = order ? inOrder(ideas, order) : ideas;
	const move = (next: IdeaMove) => {
		latest.current = moveId(latest.current ?? ideas.map((idea) => idea.id), next);
		setOrder(latest.current);
		pending.current += 1;
		save.mutate(next);
	};
	return { ideas: ordered, move };
}
