import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { cloudSessionsQueryKey, useCloudProjectsQuery, workspaceQueryKey, workspaceQueryKeyForHost } from "../hooks/useWorkspaceQuery";
import { apiErrorCode } from "../lib/api-client";
import { spawnCloudOrchestrator } from "../lib/cloud-orchestrator";
import { sessionNavigateTarget } from "../lib/navigate-to-session";
import { createOrchestrator } from "../lib/spawn-orchestrator";
import { useUiStore } from "../stores/ui-store";
import { findProjectOrchestrator, type WorkspaceSummary } from "../types/workspace";
import { ConfirmDialog } from "./ConfirmDialog";
import { Input } from "./ui/input";
import { Label } from "./ui/label";

type Target = { projectId: string; hostId?: string };

// Mounted once in the shell; every «New orchestrator» entry point raises the
// ui-store `newOrchestratorRequest` signal. A Cloud project runs a single
// orchestrator in the control plane, so there the request opens or starts it.
export function NewOrchestratorDialog() {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const queryClient = useQueryClient();
	const request = useUiStore((state) => state.newOrchestratorRequest);
	const cloudProjects = useCloudProjectsQuery().data;
	const lastNonce = useRef(request?.nonce ?? 0);
	const inputRef = useRef<HTMLInputElement>(null);
	const submitting = useRef(false);
	const [target, setTarget] = useState<Target | null>(null);
	const [name, setName] = useState("");
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const trimmed = name.trim();

	useEffect(() => {
		if (!request || request.nonce === lastNonce.current) return;
		lastNonce.current = request.nonce;
		const { projectId, hostId } = request;
		if (!hostId && cloudProjects?.some((project) => project.id === projectId)) {
			void (async () => {
				try {
					const workspaces = queryClient.getQueryData<WorkspaceSummary[]>(workspaceQueryKey) ?? [];
					const sessionId = findProjectOrchestrator(workspaces, projectId)?.id
						?? await spawnCloudOrchestrator(queryClient, projectId);
					await queryClient.invalidateQueries({ queryKey: cloudSessionsQueryKey });
					void navigate(sessionNavigateTarget(projectId, sessionId));
				} catch (cause) {
					useUiStore.getState().showGlobalToast(t("shell.couldNotSpawn"), cause instanceof Error ? cause.message : undefined, "error");
				}
			})();
			return;
		}
		// An open dialog keeps its form rather than retargeting to another project.
		if (target) return;
		setName("");
		setError(null);
		setTarget({ projectId, hostId });
	}, [cloudProjects, navigate, queryClient, request, t, target]);

	const create = async () => {
		if (!target || !trimmed || submitting.current) return;
		submitting.current = true;
		setBusy(true);
		setError(null);
		const { projectId, hostId } = target;
		try {
			const sessionId = await createOrchestrator(projectId, trimmed, hostId);
			await queryClient.invalidateQueries({ queryKey: workspaceQueryKeyForHost(hostId) });
			setTarget(null);
			void navigate(sessionNavigateTarget(projectId, sessionId, hostId));
		} catch (cause) {
			if (apiErrorCode(cause) === "AGENT_REQUIRED") {
				setTarget(null);
				useUiStore.getState().openProjectSettings(projectId, { hostId, section: "agents" });
				return;
			}
			setError(cause instanceof Error ? cause.message : t("shell.couldNotSpawn"));
		} finally {
			submitting.current = false;
			setBusy(false);
		}
	};

	return (
		<ConfirmDialog
			open={target !== null}
			title={t("newOrchestrator.title")}
			description={t("newOrchestrator.description")}
			confirmLabel={<>{t("newOrchestrator.create")}<kbd aria-hidden="true" className="opacity-60">↵</kbd></>}
			confirmDisabled={!trimmed}
			busy={busy}
			error={error}
			initialFocusRef={inputRef}
			onConfirm={() => void create()}
			onOpenChange={(open) => { if (!open) setTarget(null); }}
		>
			<Label htmlFor="new-orchestrator-name">{t("newOrchestrator.name")}</Label>
			<Input
				id="new-orchestrator-name"
				ref={inputRef}
				maxLength={100}
				autoComplete="off"
				placeholder={t("newOrchestrator.placeholder")}
				value={name}
				disabled={busy}
				onChange={(event) => setName(event.target.value)}
				onKeyDown={(event) => {
					if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
					event.preventDefault();
					void create();
				}}
			/>
		</ConfirmDialog>
	);
}
