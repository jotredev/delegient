import { ArrowLeft } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../hooks/useWorkflowAgentDefaults";
import { useSessionWorkflowPlanQuery } from "../../hooks/useWorkflowPlanQuery";
import type { WorkspaceSession } from "../../types/workspace";
import type { FileOpenOptions } from "../FileContentPane";
import { Button } from "../ui/button";
import { WorkflowActiveContext } from "./WorkflowActiveContext";
import { WorkflowDetailPanel, useSelectedNodeTitle } from "./WorkflowDetailPanel";
import { WorkflowMap, type WorkflowSelection } from "./WorkflowMap";
import type { PanelLayout } from "./panel/PanelFrame";
import { PanelSlot } from "./panel/PanelSlot";
import { panelSize } from "./panel/panel-size";
import { useWorkerQueue } from "../../hooks/useWorkerQueue";

export const WORKFLOW_TAB_KEY = "workflow";

const messageClass = "flex size-full items-center justify-center gap-3 bg-background text-control text-passive";
const PANEL_BESIDE_PX = 900;
const PANEL_SHEET_PX = 700;

/** Beside the map from 900 px, under it from 700 px, a sheet over the pane below that. Unmeasured counts as beside. */
function layoutFor(width: number): PanelLayout {
	if (width <= 0 || width >= PANEL_BESIDE_PX) return "beside";
	return width >= PANEL_SHEET_PX ? "below" : "sheet";
}

/** The body of the Workflow tab: query states, then the map and, beside it, the detail panel. */
export function WorkflowTab({ session, active, onGoToChat, onOpenFile }: {
	session: WorkspaceSession;
	/** The tab stays mounted behind others; the parent hides it. */
	active: boolean;
	onGoToChat: () => void;
	/** Opens a worker's file in a centre tab beside this one. */
	onOpenFile?: (path: string, options?: FileOpenOptions) => void;
}) {
	const { t } = useTranslation();
	const { plan, isLoading, isError, refetch } = useSessionWorkflowPlanQuery(session.id);
	const agentDefaults = useWorkflowAgentDefaults(plan?.projectId);
	const workerQueue = useWorkerQueue(plan?.projectId);
	const [selection, setSelection] = useState<WorkflowSelection>(null);
	const rootRef = useRef<HTMLDivElement>(null);
	const [pane, setPane] = useState({ width: 0, height: 0 });

	useEffect(() => {
		const el = rootRef.current;
		if (!el || typeof ResizeObserver === "undefined") return;
		const observer = new ResizeObserver((entries) => {
			const entry = entries[entries.length - 1];
			if (!entry) return;
			setPane({ width: entry.contentRect.width, height: entry.contentRect.height });
		});
		observer.observe(el);
		return () => observer.disconnect();
	}, [plan !== null]);

	// A selection of a node the plan no longer has is dropped.
	const selectedTitle = useSelectedNodeTitle(plan ?? EMPTY_PLAN_FOR_TITLES, selection?.nodeId ?? "");
	useEffect(() => {
		if (plan && selection && selectedTitle === null) setSelection(null);
	}, [plan, selection, selectedTitle]);

	// Escape closes the panel and gives focus back to the card that opened it.
	const close = useCallback(() => {
		const id = selection?.nodeId;
		setSelection(null);
		if (!id) return;
		requestAnimationFrame(() => {
			const card = rootRef.current?.querySelector<HTMLElement>(`[data-workflow-node="${CSS.escape(id)}"] button`);
			card?.focus();
		});
	}, [selection]);

	if (!plan) {
		if (isLoading) return <div className={messageClass}>{t("workflow.loading")}</div>;
		if (isError) {
			return (
				<div className={messageClass} role="alert">
					<span>{t("workflow.error")}</span>
					<Button onClick={refetch} size="sm" variant="secondary">
						{t("workflow.retry")}
					</Button>
				</div>
			);
		}
		return <div className={messageClass}>{t("workflow.empty")}</div>;
	}

	const panelOpen = selection !== null && selectedTitle !== null;
	const layout = layoutFor(pane.width);
	const size = panelSize({ pane, layout });
	return (
		<div
			className={layout === "beside" ? "relative grid size-full grid-cols-[minmax(0,1fr)_auto] gap-2 bg-background p-2" : "relative grid size-full grid-rows-[minmax(0,1fr)_auto] gap-2 bg-background p-2"}
			data-panel-layout={layout}
			data-testid="workflow-tab"
			onKeyDown={(event) => {
				if (event.key === "Escape" && panelOpen) {
					event.stopPropagation();
					close();
				}
			}}
			ref={rootRef}
		>
			{plan.nodes.length === 0 ? (
				<p className="pointer-events-none absolute inset-x-0 top-5 z-10 text-center text-control text-passive">
					{t("workflow.empty")}
				</p>
			) : null}
			<div className="min-h-0 min-w-0">
				<WorkflowMap agentDefaults={agentDefaults} queue={workerQueue.data?.entries} onGoToChat={onGoToChat} orchestratorAgent={session.provider} onSelect={setSelection} plan={plan} selection={panelOpen ? selection : null} />
			</div>
			<PanelSlot layout={layout} open={panelOpen} size={size}>
				{selection ? (
					<div className="flex size-full min-h-0 flex-col gap-1">
						{layout === "sheet" ? <SheetBack onBack={close} /> : null}
						<div className="min-h-0 flex-1">
							<WorkflowActiveContext.Provider value={active}>
								<WorkflowDetailPanel
									layout={layout}
									onClose={close}
									onOpenFile={onOpenFile}
									onSelect={setSelection}
									plan={plan}
									selection={selection}
								/>
							</WorkflowActiveContext.Provider>
						</div>
					</div>
				) : null}
			</PanelSlot>
		</div>
	);
}

/** The sheet's way back to the map: the first focusable element, focused when the sheet opens. */
function SheetBack({ onBack }: { onBack: () => void }) {
	const { t } = useTranslation();
	return (
		<Button autoFocus className="self-start" onClick={onBack} size="sm" variant="quiet">
			<ArrowLeft aria-hidden="true" />
			{t("workflow.detail.back")}
		</Button>
	);
}

// Placeholder so the title hook can run before the plan arrives.
const EMPTY_PLAN_FOR_TITLES = {
	issue: { number: 0, title: "", url: "", branch: "" },
	defaultBranch: "",
	status: "planning",
	nodes: [],
} as unknown as NonNullable<ReturnType<typeof useSessionWorkflowPlanQuery>["plan"]>;
