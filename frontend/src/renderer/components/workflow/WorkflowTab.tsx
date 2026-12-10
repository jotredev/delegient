import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useWorkflowAgentDefaults } from "../../hooks/useWorkflowAgentDefaults";
import { useSessionWorkflowPlanQuery } from "../../hooks/useWorkflowPlanQuery";
import type { WorkspaceSession } from "../../types/workspace";
import { Button } from "../ui/button";
import { WorkflowDetailPanel, useSelectedNodeTitle } from "./WorkflowDetailPanel";
import { WorkflowMap, type WorkflowSelection } from "./WorkflowMap";
import { PanelSlot } from "./panel/PanelSlot";
import { panelSize } from "./panel/panel-size";
import type { PanelWidth } from "./panel/PanelFrame";

export const WORKFLOW_TAB_KEY = "workflow";

const messageClass = "flex size-full items-center justify-center gap-3 bg-background text-control text-passive";
const PANEL_BESIDE_PX = 900;

/** The body of the Workflow tab: query states, then the map and, beside it, the detail panel. */
export function WorkflowTab({ session, onGoToChat }: {
	session: WorkspaceSession;
	/** The tab stays mounted behind others; the parent hides it. */
	active: boolean;
	onGoToChat: () => void;
}) {
	const { t } = useTranslation();
	const { plan, isLoading, isError, refetch } = useSessionWorkflowPlanQuery(session.id);
	const agentDefaults = useWorkflowAgentDefaults(plan?.projectId);
	const [selection, setSelection] = useState<WorkflowSelection>(null);
	const rootRef = useRef<HTMLDivElement>(null);
	const [beside, setBeside] = useState(true);
	const [pane, setPane] = useState({ width: 0, height: 0 });
	// Which node asked for the wide panel: a selection of another node starts narrow again.
	const [wide, setWide] = useState<{ nodeId: string; wide: boolean } | null>(null);

	useEffect(() => {
		const el = rootRef.current;
		if (!el || typeof ResizeObserver === "undefined") return;
		const observer = new ResizeObserver((entries) => {
			const entry = entries[entries.length - 1];
			if (!entry) return;
			setBeside(entry.contentRect.width >= PANEL_BESIDE_PX);
			setPane({ width: entry.contentRect.width, height: entry.contentRect.height });
		});
		observer.observe(el);
		return () => observer.disconnect();
	}, [plan !== null]);

	const selectedId = selection?.nodeId;
	const onPanelWidth = useCallback(
		(width: PanelWidth) => {
			if (!selectedId) return;
			const next = width === "wide";
			setWide((current) => (current?.nodeId === selectedId && current.wide === next ? current : { nodeId: selectedId, wide: next }));
		},
		[selectedId],
	);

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
	const panelWide = wide !== null && wide.nodeId === selection?.nodeId && wide.wide;
	const size = panelSize({ pane, beside, wide: panelWide });
	return (
		<div
			className={beside ? "relative grid size-full grid-cols-[minmax(0,1fr)_auto] gap-2 bg-background p-2" : "relative grid size-full grid-rows-[minmax(0,1fr)_auto] gap-2 bg-background p-2"}
			data-panel-layout={beside ? "beside" : "below"}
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
				<WorkflowMap agentDefaults={agentDefaults} onGoToChat={onGoToChat} orchestratorAgent={session.provider} onSelect={setSelection} plan={plan} selection={panelOpen ? selection : null} />
			</div>
			<PanelSlot layout={beside ? "beside" : "below"} nodeId={selection?.nodeId ?? ""} open={panelOpen} size={size}>
				{selection ? (
					<WorkflowDetailPanel
						layout={beside ? "beside" : "below"}
						onClose={close}
						onSelect={setSelection}
						onWidth={onPanelWidth}
						plan={plan}
						selection={selection}
					/>
				) : null}
			</PanelSlot>
		</div>
	);
}

// Placeholder so the title hook can run before the plan arrives.
const EMPTY_PLAN_FOR_TITLES = {
	issue: { number: 0, title: "", url: "", branch: "" },
	defaultBranch: "",
	status: "planning",
	nodes: [],
} as unknown as NonNullable<ReturnType<typeof useSessionWorkflowPlanQuery>["plan"]>;
