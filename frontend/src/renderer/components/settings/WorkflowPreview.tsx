import { useEffect, useMemo, useState } from "react";
import { useReducedMotion } from "motion/react";
import { useTranslation } from "react-i18next";
import { Maximize2, Minimize2 } from "@/components/app-icons";
import type { WorkflowAgentDefaults } from "../../lib/workflow-agent";
import { previewParts, previewScenes, type PreviewLabels, type PreviewSettings, type PreviewStep } from "../../lib/workflow-preview";
import { cn } from "../../lib/utils";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "../ui/dialog";
import { WorkflowMap } from "../workflow/WorkflowMap";

const PART_NAMES = 20;
const noop = () => undefined;

/** The step the preview jumps to when a setting changes: the one that setting decides. */
const STEP_OF: Record<keyof PreviewSettings, PreviewStep> = {
	workers: "workers",
	join: "join",
	autoReview: "review",
	rounds: "fix",
	autoMerge: "integrate",
};

type Step = { step: PreviewStep; title: string; detail: string };

function useSteps({ workers, join, autoReview, rounds, autoMerge }: PreviewSettings): Step[] {
	const { t } = useTranslation();
	const single = previewParts(workers) === 1;
	return [
		{
			step: "create",
			title: t("settings.workflow.step.create"),
			detail: single
				? t("settings.workflow.step.createOne")
				: workers === 0
					? t("settings.workflow.step.createUnlimited")
					: t("settings.workflow.step.createMany", { limit: workers }),
		},
		{
			step: "workers",
			title: t(single ? "settings.workflow.step.workersOne" : "settings.workflow.step.workersMany"),
			detail: t(single ? "settings.workflow.step.workersOneDetail" : "settings.workflow.step.workersManyDetail"),
		},
		...(single
			? []
			: [{ step: "join" as const, title: t(join ? "settings.workflow.step.join" : "settings.workflow.step.joinYou"), detail: t("settings.workflow.step.joinDetail") }]),
		{
			step: "review",
			title: t(!autoReview ? "settings.workflow.step.reviewManual" : single ? "settings.workflow.step.reviewOne" : "settings.workflow.step.reviewAll"),
			detail: t(autoReview ? "settings.workflow.step.reviewDetail" : "settings.workflow.step.reviewManualDetail"),
		},
		{
			step: "fix",
			title: t(single ? "settings.workflow.step.fixOne" : "settings.workflow.step.fixMany"),
			detail: !autoReview
				? t("settings.workflow.step.fixManual")
				: rounds === 0
					? t("settings.workflow.step.fixUnlimited")
					: t("settings.workflow.step.fixLimit", { limit: rounds }),
		},
		{
			step: "integrate",
			title: t(autoMerge ? "settings.workflow.step.integrateAuto" : "settings.workflow.step.integrateYou"),
			detail: t(autoMerge ? "settings.workflow.step.integrateAutoDetail" : "settings.workflow.step.integrateYouDetail"),
		},
	];
}

/**
 * The project's flow from issue to main as the settings describe it: the Workflow view's own
 * cards playing a sample, the workers at once and the steps in words. With reduced motion it
 * stands still on the step the last setting decides.
 */
export function WorkflowPreview({ settings, agentDefaults }: { settings: PreviewSettings; agentDefaults?: WorkflowAgentDefaults }) {
	const { t } = useTranslation();
	const reduceMotion = useReducedMotion() ?? false;
	const [now] = useState(() => Date.now());
	const [expanded, setExpanded] = useState(false);
	const { workers, join, autoReview, rounds, autoMerge } = settings;
	const labels = useMemo<PreviewLabels>(
		() => ({
			issueTitle: t("settings.workflow.sample.issue"),
			singleTitle: t("settings.workflow.sample.single"),
			fixTitle: t("settings.workflow.sample.fix"),
			partTitle: (index) => t(`settings.workflow.sample.part${(index % PART_NAMES) + 1}` as "settings.workflow.sample.part1"),
		}),
		[t],
	);
	const scenes = useMemo(
		() => previewScenes({ workers, join, autoReview, rounds, autoMerge }, labels, now),
		[workers, join, autoReview, rounds, autoMerge, labels, now],
	);
	const first = (step: PreviewStep) => Math.max(0, scenes.findIndex((scene) => scene.step === step));

	const [index, setIndex] = useState(() => (reduceMotion ? first("workers") : 0));
	// Adjusted while rendering, so the old step is never drawn with the new settings.
	const [seen, setSeen] = useState(settings);
	const changed = (Object.keys(STEP_OF) as (keyof PreviewSettings)[]).find((key) => seen[key] !== settings[key]);
	if (changed) {
		setSeen(settings);
		setIndex(first(STEP_OF[changed]));
	}
	const scene = scenes[index] ?? scenes[0];
	useEffect(() => {
		if (reduceMotion) return;
		const timer = window.setTimeout(() => setIndex((current) => (current + 1) % scenes.length), scene.ms);
		return () => window.clearTimeout(timer);
	}, [reduceMotion, scene, scenes.length]);

	const steps = useSteps(settings);
	const parts = previewParts(workers);
	const map = (
		<WorkflowMap
			agentDefaults={agentDefaults}
			onGoToChat={noop}
			onSelect={noop}
			plan={scene.plan}
			preview={{ parts }}
			selection={null}
		/>
	);
	const status = (
		<>
			<div className="flex flex-wrap items-center gap-x-3 gap-y-1.5" data-testid="workflow-preview-workers">
				<div aria-hidden="true" className="flex flex-wrap gap-1">
					{Array.from({ length: parts }, (_, i) => (
						<span className={cn("size-2.5 rounded-[3px]", i < scene.working ? "bg-(--color-accent-solid,var(--color-primary))" : "bg-foreground/15")} key={i} />
					))}
				</div>
				<span className="text-xs text-muted-foreground tabular-nums">
					{workers === 0
						? t("settings.workflow.preview.workingUnlimited", { used: scene.working })
						: t("settings.workflow.preview.working", { used: scene.working, count: parts })}
				</span>
			</div>
			<ol className="flex flex-col gap-1">
				{steps.map((step, i) => {
					const current = step.step === scene.step;
					return (
						<li
							aria-current={current ? "step" : undefined}
							className={cn("flex gap-2.5 rounded-lg px-2 py-1 transition-colors motion-reduce:transition-none", current && "bg-foreground/5")}
							key={step.step}
						>
							<span
								aria-hidden="true"
								className={cn(
									"grid size-5 shrink-0 place-items-center rounded-full text-[11px] font-semibold tabular-nums",
									current ? "bg-foreground text-background" : "bg-foreground/10 text-muted-foreground",
								)}
							>
								{i + 1}
							</span>
							<span className="min-w-0 text-xs leading-5">
								<span className="font-medium text-foreground">{step.title}</span>{" "}
								<span className="text-muted-foreground">{step.detail}</span>
							</span>
						</li>
					);
				})}
			</ol>
		</>
	);

	return (
		<div className="flex flex-col gap-3 p-3" data-testid="workflow-preview">
			<div className="relative aspect-[100/46] w-full">
				{expanded ? null : map}
				<Button className="absolute top-2 right-2 z-10 gap-1.5" onClick={() => setExpanded(true)} size="sm" type="button" variant="secondary">
					<Maximize2 aria-hidden="true" className="size-icon-sm" />
					{t("settings.workflow.preview.expand")}
				</Button>
			</div>
			{status}
			<Dialog onOpenChange={setExpanded} open={expanded}>
				<DialogContent
					className="z-overlay h-[calc(100vh-3rem)] w-[calc(100vw-3rem)] max-w-none gap-3 p-3 sm:max-w-none"
					showCloseButton={false}
				>
					<DialogTitle className="sr-only">{t("settings.workflow.preview.aria")}</DialogTitle>
					<DialogDescription className="sr-only">{t("settings.workflow.howTitle")}</DialogDescription>
					<div className="relative min-h-0 flex-1">
						{expanded ? map : null}
						<Button className="absolute top-2 right-2 z-10 gap-1.5" onClick={() => setExpanded(false)} size="sm" type="button" variant="secondary">
							<Minimize2 aria-hidden="true" className="size-icon-sm" />
							{t("settings.workflow.preview.close")}
						</Button>
					</div>
					<div className="flex max-h-[40%] shrink-0 flex-col gap-3 overflow-y-auto">{status}</div>
				</DialogContent>
			</Dialog>
		</div>
	);
}
