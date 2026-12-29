import { useQuery } from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { LayoutDashboard, Plus, SquareTerminal } from "@/components/app-icons";
import { useHostConnection } from "../hooks/useHostConnection";
import type { ProjectTerminals } from "../hooks/useProjectTerminals";
import type { ShellTerminal } from "../hooks/useShellTerminals";
import { clientForSessionHost } from "../lib/host-clients";
import type { HostId } from "../lib/hosts";
import { useShellMaybe } from "../lib/shell-context";
import { createTerminalMux, muxUrlFromApiBase } from "../lib/terminal-mux";
import { clampTerminalFontSize, initialTerminalFontSize, terminalFontSizeStorageKey } from "../lib/terminal-font-size";
import { handleTerminalTabListKeyDown } from "../lib/terminal-tabs";
import { useResolvedTheme } from "../stores/ui-store";
import { EndedShellTerminal } from "./EndedShellTerminal";
import { ShellTerminalTab } from "./ShellTerminalTab";
import { TabPillGroupContext, TerminalTabFrame } from "./TerminalTabFrame";
import { TerminalPane } from "./TerminalPane";
import { Button } from "./ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";

/** The board's top bar once its project has terminals: the board, then one tab per shell and ＋. */
export function ProjectTerminalTabs({ terminals, boardLabel }: { terminals: ProjectTerminals; boardLabel: string }) {
	const { t } = useTranslation();
	const { shells, active } = terminals;
	const defaultLabel = (title: string) => {
		const number = /^Terminal (\d+)$/.exec(title)?.[1];
		if (!number) return undefined;
		return number === "1" ? t("terminal.projectTab") : t("terminal.projectTabNumbered", { number });
	};
	return (
		<div className="flex min-w-0 items-stretch self-stretch [-webkit-app-region:no-drag]">
			<TabPillGroupContext.Provider value="project-strip">
				<div
					aria-label={t("terminal.tabsAria")}
					className="scrollbar-none flex min-w-0 items-stretch overflow-x-auto"
					data-tab-strip
					onKeyDown={handleTerminalTabListKeyDown}
					role="tablist"
				>
					<div className="flex items-stretch">
						<TerminalTabFrame
							active={!active}
							buttonProps={{
								"aria-selected": !active,
								onClick: () => terminals.show(undefined),
								role: "tab",
								tabIndex: active ? -1 : 0,
								type: "button",
							}}
							icon={<LayoutDashboard aria-hidden="true" className="size-icon-sm" />}
							label={boardLabel}
						/>
					</div>
					{shells.map((shell) => (
						<div className="flex items-stretch" key={shell.handleId}>
							<ShellTerminalTab
								appearance="connected"
								closeShortcut={false}
								defaultLabel={defaultLabel(shell.title)}
								isActive={shell.handleId === active?.handleId}
								onClose={() => terminals.close(shell.handleId)}
								onRename={(title) => terminals.rename(shell.handleId, title)}
								onSelect={() => terminals.show(shell.handleId)}
								shell={shell}
								stripShells={shells}
							/>
						</div>
					))}
				</div>
			</TabPillGroupContext.Provider>
			<div className="flex shrink-0 items-center" data-tab-strip-action>
				<Tooltip>
					<TooltipTrigger asChild>
						<Button size="icon-sm" aria-label={t("terminal.newProject")} data-telemetry-id="tab.new" onClick={terminals.add} type="button" variant="quiet">
							<Plus aria-hidden="true" className="size-icon-md" />
						</Button>
					</TooltipTrigger>
					<TooltipContent side="bottom">{t("terminal.newProject")}</TooltipContent>
				</Tooltip>
			</div>
		</div>
	);
}

/** The branch checked out in the project folder, re-read while the terminal is on screen. */
function useProjectBranch(projectId: string, hostId?: HostId) {
	return useQuery({
		queryKey: ["project-current-branch", hostId ?? "", projectId],
		queryFn: async () => {
			const { data, error } = await clientForSessionHost(hostId).GET("/api/v1/projects/{id}", {
				params: { path: { id: projectId } },
			});
			if (error) throw error;
			const project = data?.project;
			return (project && "currentBranch" in project ? project.currentBranch : undefined) ?? "";
		},
		// The user can switch branches in this very terminal.
		refetchInterval: 5_000,
		retry: false,
	}).data;
}

export function ProjectTerminalPanel({ shell, projectId, projectPath, hostId }: { shell: ShellTerminal; projectId: string; projectPath: string; hostId?: HostId }) {
	const { t } = useTranslation();
	const theme = useResolvedTheme();
	const daemonStatus = useShellMaybe()?.daemonStatus;
	const { baseUrl: remoteBase } = useHostConnection(hostId);
	const remoteCreateMux = useMemo(
		() => remoteBase ? () => createTerminalMux(muxUrlFromApiBase(remoteBase)) : undefined,
		[remoteBase],
	);
	const [fontSize, setFontSize] = useState(initialTerminalFontSize);
	const updateFontSize = useCallback((delta: number) => {
		setFontSize((current) => {
			const next = clampTerminalFontSize(current + delta);
			window.localStorage?.setItem(terminalFontSizeStorageKey, String(next));
			return next;
		});
	}, []);
	const branch = useProjectBranch(projectId, hostId);
	const path = (shell.workingDir || projectPath).replace(/^\/(?:Users|home)\/[^/]+/, "~");

	return (
		<div className="flex min-h-0 flex-1 flex-col" data-testid="project-terminal">
			<div className="flex h-8 shrink-0 items-center gap-2 border-b border-border px-3 text-xs text-muted-foreground" data-testid="project-terminal-header">
				<SquareTerminal aria-hidden="true" className="size-icon-sm shrink-0" />
				<span className="min-w-0 truncate" title={path}>{path}</span>
				{branch ? <span className="max-w-content-max shrink-0 truncate rounded-full bg-raised px-2 font-mono text-foreground">{branch}</span> : null}
			</div>
			<div aria-label={t("terminal.shellAria")} className="min-h-0 flex-1" role="tabpanel">
				{shell.endedAt ? (
					<EndedShellTerminal hostId={hostId} shell={shell} />
				) : hostId && !remoteBase ? null : (
					<TerminalPane
						key={hostId ? `${hostId}:${shell.handleId}` : undefined}
						createMux={hostId ? remoteCreateMux : undefined}
						daemonReady={hostId ? Boolean(remoteBase) : daemonStatus ? daemonStatus.state === "ready" : true}
						focusRequested
						fontSize={fontSize}
						onChangeFontSize={updateFontSize}
						terminalTarget={{ kind: "shell", handleId: shell.handleId, generation: shell.createdAt, title: shell.title }}
						theme={theme}
					/>
				)}
			</div>
		</div>
	);
}
