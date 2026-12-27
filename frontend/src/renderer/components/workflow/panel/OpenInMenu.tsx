import { useTranslation } from "react-i18next";
import { ChevronDown, Copy } from "@/components/app-icons";
import type { OpenTargetId } from "../../../../shared/editor-handoff";
import { editorHandoffErrorMessage, useEditorHandoffState, useOpenSessionTarget } from "../../../hooks/useEditorHandoff";
import { useUiStore } from "../../../stores/ui-store";
import { OpenTargetIcon } from "../../OpenTargetIcon";
import { Button } from "../../ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "../../ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../ui/tooltip";

/**
 * «Abrir en»: the topbar's editor button (main button with the preferred editor's real app icon,
 * chevron with Finder, Terminal and every installed editor) but for a session's worktree, or for ONE
 * file of it at a line. A deleted
 * file has nothing to open, so both buttons are disabled with the reason as their tooltip.
 * ⌘O stays with the topbar.
 */
export function OpenInMenu({ sessionId, projectId, path, line = null, deleted = false }: { sessionId: string; projectId: string; path?: string; line?: number | null; deleted?: boolean }) {
	const { t } = useTranslation();
	const stateQuery = useEditorHandoffState(sessionId);
	const open = useOpenSessionTarget();
	const showGlobalToast = useUiStore((state) => state.showGlobalToast);
	const state = stateQuery.data;
	const targets = state?.targets ?? [];
	const editors = targets.filter((target) => target.kind === "editor");
	const preferred = editors.find((target) => target.id === state?.preferredEditorId);
	const fileManager = targets.find((target) => target.kind === "file_manager");
	const mainTarget = preferred ?? fileManager;
	const others = targets.filter((target) => target.kind === "file_manager" || target.kind === "terminal");
	const workspaceAvailable = state?.workspaceAvailable === true;
	const busy = stateQuery.isPending || open.isPending;
	const mainDisabled = deleted || busy || !workspaceAvailable || !mainTarget;
	const menuDisabled = deleted || busy || !workspaceAvailable || targets.length === 0;

	const launch = (targetId?: OpenTargetId) => {
		const target = targetId ? targets.find((entry) => entry.id === targetId) : preferred;
		open
			.mutateAsync({ sessionId, projectId, ...(targetId ? { targetId } : {}), ...(path ? { path } : {}), ...(line !== null ? { line } : {}) })
			.catch((error: unknown) => {
				showGlobalToast(t("workflow.open.failed"), `${target?.name ?? ""} ${error instanceof Error ? error.message : ""}`.trim(), "error");
			});
	};
	const copyPath = async () => {
		if (!path) return;
		try {
			await navigator.clipboard.writeText(path);
			showGlobalToast(t("terminal.copiedToClipboard"), undefined, { tone: "success", placement: "bottom-center", dedupeKey: "path-copied" });
		} catch (error) {
			showGlobalToast(t("workflow.open.failed"), editorHandoffErrorMessage(error) ?? undefined, "error");
		}
	};

	const mainName = mainTarget?.name ?? "";
	const mainTip = deleted
		? t("workflow.open.deleted")
		: !workspaceAvailable && state
			? (state.unavailableReason ?? t("editor.workspaceUnavailable"))
			: line !== null
				? t("workflow.open.mainAtLine", { line, editor: mainName })
				: t("workflow.open.main", { editor: mainName });

	return (
		<div className="inline-flex shrink-0 items-center rounded-[10px] bg-(--sb-chip)" data-testid="open-in-menu">
			<Tooltip>
				<TooltipTrigger asChild>
					<span className="inline-flex">
						<Button aria-label={mainTip} disabled={mainDisabled} onClick={() => (preferred ? launch() : mainTarget && launch(mainTarget.id))} size="icon-sm" type="button" variant="quiet">
							<OpenTargetIcon className="size-icon-md" target={mainTarget} />
						</Button>
					</span>
				</TooltipTrigger>
				<TooltipContent>{mainTip}</TooltipContent>
			</Tooltip>
			<DropdownMenu onOpenChange={(isOpen) => { if (isOpen) void stateQuery.refreshTargets().catch(() => stateQuery.refetch()); }}>
				<Tooltip>
					<TooltipTrigger asChild>
						<span className="inline-flex">
							<DropdownMenuTrigger asChild>
								<Button aria-label={t("workflow.open.more")} disabled={menuDisabled} size="icon-sm" type="button" variant="quiet">
									<ChevronDown aria-hidden="true" className="size-icon-sm" />
								</Button>
							</DropdownMenuTrigger>
						</span>
					</TooltipTrigger>
					<TooltipContent>{deleted ? t("workflow.open.deleted") : t("workflow.open.more")}</TooltipContent>
				</Tooltip>
				<DropdownMenuContent align="end" className="min-w-52">
					{[...others, ...editors].map((target) => (
						<DropdownMenuItem key={target.id} onSelect={() => launch(target.id)}>
							<OpenTargetIcon className="size-icon-sm" target={target} />
							{target.name}
						</DropdownMenuItem>
					))}
					{path ? (
						<DropdownMenuItem onSelect={() => void copyPath()}>
							<Copy aria-hidden="true" className="size-icon-sm" />
							{t("editor.copyPath")}
						</DropdownMenuItem>
					) : null}
				</DropdownMenuContent>
			</DropdownMenu>
		</div>
	);
}

/**
 * «Abrir en» when there is no local file to open (the worker's worktree is gone and the changes
 * come from the pull request): a disabled button that says why, and asks the daemon for nothing.
 */
export function OpenInUnavailable({ reason }: { reason: string }) {
	return (
		<div className="inline-flex shrink-0 items-center rounded-[10px] bg-(--sb-chip)" data-testid="open-in-unavailable">
			<Tooltip>
				<TooltipTrigger asChild>
					<span className="inline-flex">
						<Button aria-label={reason} disabled size="icon-sm" type="button" variant="quiet">
							<OpenTargetIcon className="size-icon-md" target={undefined} />
						</Button>
					</span>
				</TooltipTrigger>
				<TooltipContent>{reason}</TooltipContent>
			</Tooltip>
		</div>
	);
}
