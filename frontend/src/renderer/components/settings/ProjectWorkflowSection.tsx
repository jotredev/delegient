import type { ReactNode } from "react";
import { ProjectSettingsSection } from "@aoagents/product-ui";
import { useTranslation } from "react-i18next";
import type { WorkflowAgentDefaults } from "../../lib/workflow-agent";
import { cn } from "../../lib/utils";
import type { ProjectSettingsDraft } from "../ProjectSettingsEditor";
import { Switch } from "../ui/switch";
import { SettingsOptionMenu } from "./SettingsOptionMenu";
import { SettingsRow } from "./SettingsRow";
import { WorkflowPreview } from "./WorkflowPreview";

/** The worker limits a project can choose; "0" is unlimited. */
export const WORKER_LIMIT_OPTIONS = ["1", "3", "5", "10", "20", "0"] as const;
/** The correction round limits a project can choose; "0" is unlimited. */
export const REVIEW_ROUND_OPTIONS = ["1", "3", "5", "0"] as const;

export const DEFAULT_WORKER_LIMIT = 5;
export const DEFAULT_REVIEW_ROUNDS = 3;

type Field = "maxParallelWorkers" | "autoMergeSubPRs" | "autoReview" | "reviewRounds" | "autoMerge";

/** The project's «Workflow» page: the preview and the five settings that decide the flow. */
export function ProjectWorkflowSection({
	draft,
	onChange,
	settingRow,
	agentDefaults,
}: {
	draft: ProjectSettingsDraft;
	onChange: (values: Partial<ProjectSettingsDraft>) => void;
	/** Wraps a row with the editor's unsaved-change feedback. */
	settingRow: (id: string, fields: (keyof ProjectSettingsDraft)[], content: ReactNode) => ReactNode;
	agentDefaults?: WorkflowAgentDefaults;
}) {
	const { t } = useTranslation();
	const workers = draft.maxParallelWorkers ?? String(DEFAULT_WORKER_LIMIT);
	const rounds = draft.reviewRounds ?? String(DEFAULT_REVIEW_ROUNDS);
	const join = draft.autoMergeSubPRs ?? true;
	const autoMerge = draft.autoMerge ?? false;
	const single = workers === "1";

	const workersLabel = t("settings.project.workerLimit.label");
	const workersHint = single
		? t("settings.workflow.workersHintOne")
		: workers === "0"
			? t("settings.workflow.workersHintUnlimited")
			: t("settings.workflow.workersHint", { limit: Number(workers) });
	const roundsLabel = t("settings.workflow.rounds");

	const row = (field: Field, content: ReactNode) => settingRow(field, [field], content);
	const toggle = (field: Field, label: string, hint: string, checked: boolean, disabled = false) =>
		row(
			field,
			<SettingsRow className={cn(disabled && "opacity-50")} description={hint} label={label}>
				<Switch aria-label={label} checked={checked} disabled={disabled} onCheckedChange={(value) => onChange({ [field]: value })} />
			</SettingsRow>,
		);

	return (
		<>
			<ProjectSettingsSection grouped title={t("settings.workflow.howTitle")}>
				<WorkflowPreview
					agentDefaults={agentDefaults}
					settings={{ workers: Number(workers), join, autoReview: draft.autoReview, rounds: Number(rounds), autoMerge }}
				/>
			</ProjectSettingsSection>
			<ProjectSettingsSection grouped title={t("settings.workflow.workersTitle")}>
				{row(
					"maxParallelWorkers",
					<SettingsRow description={workersHint} label={workersLabel}>
						<SettingsOptionMenu
							aria-label={workersLabel}
							onChange={(maxParallelWorkers) => onChange({ maxParallelWorkers })}
							options={WORKER_LIMIT_OPTIONS.map((value) => ({ value, label: value === "0" ? t("settings.project.workerLimit.unlimited") : value }))}
							triggerClassName="w-fit"
							value={workers}
						/>
					</SettingsRow>,
				)}
				{toggle("autoMergeSubPRs", t("settings.workflow.join"), t("settings.workflow.joinHint"), join, single)}
			</ProjectSettingsSection>
			<ProjectSettingsSection grouped title={t("settings.workflow.reviewTitle")}>
				{toggle("autoReview", t("settings.workflow.autoReview"), t("settings.workflow.autoReviewHint"), draft.autoReview)}
				{row(
					"reviewRounds",
					<SettingsRow
						className={cn(!draft.autoReview && "opacity-50")}
						description={
							<>
								{t("settings.workflow.roundsHint")}{" "}
								{rounds === "0" ? (
									<span className="text-warning">{t("settings.workflow.roundsHintUnlimited")}</span>
								) : (
									t("settings.workflow.roundsHintLimit", { count: Number(rounds) })
								)}
							</>
						}
						label={roundsLabel}
					>
						<SettingsOptionMenu
							aria-label={roundsLabel}
							disabled={!draft.autoReview}
							onChange={(reviewRounds) => onChange({ reviewRounds })}
							options={REVIEW_ROUND_OPTIONS.map((value) => ({ value, label: value === "0" ? t("settings.workflow.roundsUnlimited") : value }))}
							triggerClassName="w-fit"
							value={rounds}
						/>
					</SettingsRow>,
				)}
			</ProjectSettingsSection>
			<ProjectSettingsSection grouped title={t("settings.workflow.integrationTitle")}>
				{toggle("autoMerge", t("settings.workflow.autoMerge"), t("settings.workflow.autoMergeHint"), autoMerge)}
			</ProjectSettingsSection>
		</>
	);
}
