import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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

export function usePlanningIdeas(projectId: string) {
	return useQuery({
		queryKey: [...planningQueryRoot, "ideas", projectId],
		queryFn: async () =>
			unwrap(await apiClient.GET("/api/v1/projects/{projectId}/planning/ideas", { params: { path: { projectId } } })).ideas,
	});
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
