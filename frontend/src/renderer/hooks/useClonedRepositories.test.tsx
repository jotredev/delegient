import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { PropsWithChildren } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { apiClient } from "../lib/api-client";
import { repositoryKey, useClonedRepositories } from "./useClonedRepositories";

function wrapper(queryClient: QueryClient) {
	return ({ children }: PropsWithChildren) => <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
}

describe("repositoryKey", () => {
	it("normalizes full names and GitHub URLs", () => {
		expect(repositoryKey("Acme/App")).toBe("acme/app");
		expect(repositoryKey("https://github.com/Acme/App.git")).toBe("acme/app");
		expect(repositoryKey("git@github.com:acme/app.git")).toBe("acme/app");
		expect(repositoryKey("https://gitlab.com/a/b")).toBeNull();
	});
});

describe("useClonedRepositories", () => {
	afterEach(() => vi.restoreAllMocks());

	function mockApi() {
		return vi.spyOn(apiClient, "GET").mockImplementation((async (path: string, options?: { params?: { path?: { id: string } } }) => {
			if (path === "/api/v1/projects") {
				return { data: { projects: [{ id: "p1", kind: "single_repo" }, { id: "p2", kind: "single_repo" }, { id: "p3", kind: "workspace" }] } };
			}
			const details: Record<string, object> = {
				p1: { status: "ok", project: { id: "p1", kind: "single_repo", repo: "old/name", canonicalRepo: "Acme/App" } },
				p2: { status: "ok", project: { id: "p2", kind: "single_repo", repo: "me/tool" } },
				p3: { status: "ok", project: { id: "p3", kind: "workspace", repo: "x/y" } },
			};
			return { data: details[options?.params?.path?.id ?? ""] };
		}) as never);
	}

	it("collects the repositories of local single-repo projects", async () => {
		mockApi();
		const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
		const { result } = renderHook(() => useClonedRepositories(true), { wrapper: wrapper(client) });
		await waitFor(() => expect(result.current.size).toBe(2));
		expect([...result.current].sort()).toEqual(["acme/app", "me/tool"]);
	});

	it("keeps the same Set while the contents are unchanged", async () => {
		mockApi();
		const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
		const { result, rerender } = renderHook(() => useClonedRepositories(true), { wrapper: wrapper(client) });
		await waitFor(() => expect(result.current.size).toBe(2));
		const first = result.current;
		rerender();
		rerender();
		expect(result.current).toBe(first);
	});

	it("does nothing when disabled", async () => {
		const spy = mockApi();
		const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
		const { result } = renderHook(() => useClonedRepositories(false), { wrapper: wrapper(client) });
		await new Promise((resolve) => setTimeout(resolve, 20));
		expect(result.current.size).toBe(0);
		expect(spy).not.toHaveBeenCalled();
	});
});
