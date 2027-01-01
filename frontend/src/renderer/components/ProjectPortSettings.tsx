import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ProjectSettingsSection } from "@aoagents/product-ui";
import type { components } from "../../api/schema";
import { AoError } from "../../../../packages/shared/telemetry/ao-error";
import { apiClient } from "../lib/api-client";
import { apiErrorException } from "../lib/api-error-exception";
import { inProjectConfigQueue } from "../lib/project-config-queue";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "./ui/select";

type Project = components["schemas"]["Project"];
type PortVariable = components["schemas"]["ProjectPortVariable"];
type Override = "auto" | "move" | "keep";

const skippedReason = {
	not_a_file: "settings.project.portsReasonNotFile",
	too_large: "settings.project.portsReasonTooLarge",
	outside_project: "settings.project.portsReasonOutside",
	unreadable: "settings.project.portsReasonUnreadable",
} as const;

/** Which ports move in a session's copy, by variable name. Values never reach the renderer. */
export function ProjectPortSettings({ projectId }: { projectId: string }) {
	const { t } = useTranslation();
	const queryClient = useQueryClient();
	// Under the project's key, so saving its variables reads this again.
	const queryKey = ["project", projectId, "port-variables"];
	const query = useQuery({
		queryKey,
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/projects/{id}/port-variables", { params: { path: { id: projectId } } });
			if (error) throw apiErrorException(error);
			return data;
		},
	});
	const correct = useMutation({
		mutationFn: ({ name, override }: { name: string; override: Override }) => inProjectConfigQueue(projectId, async () => {
			// Refresh before the whole-config PUT so this cannot erase changes made elsewhere.
			const current = await apiClient.GET("/api/v1/projects/{id}", { params: { path: { id: projectId } } });
			if (current.error) throw apiErrorException(current.error);
			if (current.data?.status !== "ok" || !current.data.project) throw new AoError("PROJECT_DEGRADED", t("settings.project.degraded"));
			const project = current.data.project as Project;
			const portOverrides = { ...project.config?.portOverrides };
			if (override === "auto") delete portOverrides[name];
			else portOverrides[name] = override;
			const { error } = await apiClient.PUT("/api/v1/projects/{id}", {
				params: { path: { id: projectId } },
				body: { displayName: project.name, config: { ...project.config, portOverrides } },
			});
			if (error) throw apiErrorException(error);
		}),
		onSettled: () => queryClient.invalidateQueries({ queryKey: ["project", projectId] }),
	});
	// The section keeps its text and title while the project's files are read, so
	// only the rows change once they arrive.
	if (query.isLoading) return <div className="flex flex-col gap-(--size-settings-section-inner-gap)" aria-busy="true" aria-label={t("settings.project.loading")}>
		<p className="px-(--settings-row-inset) text-sm leading-5 text-settings-muted">{t("settings.project.portsDescription")}</p>
		<ProjectSettingsSection title={t("settings.project.portsTitle")} grouped>
			<div className="settings-row-bar" />
		</ProjectSettingsSection>
	</div>;
	const failure = query.error ?? correct.error;
	const variables: PortVariable[] = query.data?.variables ?? [];
	const skipped = query.data?.skippedFiles ?? [];
	return <div className="flex flex-col gap-(--size-settings-section-inner-gap)">
		<p className="px-(--settings-row-inset) text-sm leading-5 text-settings-muted">{t("settings.project.portsDescription")}</p>
		{query.data ? <ProjectSettingsSection title={t("settings.project.portsTitle")} grouped>
			{variables.length === 0 && skipped.length === 0 ? <div className="settings-row-bar"><span className="text-sm leading-5 text-settings-label">{t("settings.project.portsEmpty")}</span></div> : null}
			{variables.map((variable) => <div className="settings-row-bar gap-2" key={variable.name}>
				<span className="flex min-w-0 flex-1 flex-col">
					<span className="truncate font-mono text-sm text-settings-label">{variable.name}</span>
					<span className="text-xs text-settings-muted">{variable.conflict === "values" ? t("settings.project.portsConflictValues")
						: variable.conflict === "ports" && !variable.moved ? t("settings.project.portsConflictPorts")
						: variable.moved ? t("settings.project.portsMoves") : t("settings.project.portsStays")}</span>
				</span>
				{variable.conflict === "values" ? null : <Select disabled={correct.isPending} value={variable.override ?? "auto"} onValueChange={(value) => correct.mutate({ name: variable.name, override: value as Override })}>
					<SelectTrigger aria-label={t("settings.project.portsControl", { name: variable.name })} className="w-40 shrink-0"><SelectValue /></SelectTrigger>
					<SelectContent>
						<SelectItem value="auto">{t("settings.project.portsAuto")}</SelectItem>
						<SelectItem value="move">{t("settings.project.portsMove")}</SelectItem>
						<SelectItem value="keep">{t("settings.project.portsKeep")}</SelectItem>
					</SelectContent>
				</Select>}
			</div>)}
			{skipped.map((file) => <div className="settings-row-bar gap-2" key={file.path}>
				<span className="min-w-0 flex-1 truncate font-mono text-sm text-settings-label">{file.path}</span>
				<span className="text-xs text-settings-muted">{t(skippedReason[file.reason])}</span>
			</div>)}
		</ProjectSettingsSection> : null}
		{failure ? <p role="alert" className="px-(--settings-row-inset) text-xs text-error">{failure instanceof Error ? failure.message : t("settings.project.loadFailed")}</p> : null}
	</div>;
}
