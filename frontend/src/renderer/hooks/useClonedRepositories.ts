import { useQueries, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { apiClient } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";

const repositoryPattern = /^(?:https:\/\/github\.com\/|git@github\.com:)?([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/i;

// owner/name, lowercased, from owner/name or a GitHub clone URL; null otherwise.
export function repositoryKey(fullNameOrUrl: string): string | null {
	const match = repositoryPattern.exec(fullNameOrUrl.trim());
	return match ? `${match[1]}/${match[2]}`.toLowerCase() : null;
}

const none: ReadonlySet<string> = new Set();

// Lowercase owner/name of every local single-repo project, so the clone dialog
// can mark repositories that are already projects. Empty until loaded, when
// disabled, or on error.
export function useClonedRepositories(enabled: boolean): ReadonlySet<string> {
	const list = useQuery({
		queryKey: ["projects", "clone-list"],
		enabled,
		staleTime: 30_000,
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/projects");
			if (error) throw apiErrorException(error);
			return data?.projects ?? [];
		},
	});
	const ids = useMemo(() => (list.data ?? []).filter((project) => project.kind === "single_repo").map((project) => project.id), [list.data]);
	const details = useQueries({
		queries: ids.map((id) => ({
			queryKey: ["project", id],
			enabled,
			staleTime: 30_000,
			queryFn: async () => {
				const { data, error } = await apiClient.GET("/api/v1/projects/{id}", { params: { path: { id } } });
				if (error) throw apiErrorException(error);
				if (data?.status !== "ok") return undefined;
				return data.project;
			},
		})),
	});
	// useQueries returns a new array every render, so key the Set on its contents.
	const joined = enabled
		? details
				.flatMap((query) => {
					const project = query.data;
					if (!project || project.kind !== "single_repo" || !("repo" in project)) return [];
					const key = repositoryKey(project.canonicalRepo || project.repo || "");
					return key ? [key] : [];
				})
				.sort()
				.join("\n")
		: "";
	return useMemo(() => (joined ? new Set(joined.split("\n")) : none), [joined]);
}
