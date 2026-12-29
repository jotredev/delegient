import type { TFunction } from "i18next";
import { orchestratorName, type WorkspaceSession } from "../types/workspace";

/** The orchestrator's tab: «Orchestrator · <name>», or just «Orchestrator» while unnamed. */
export function orchestratorTabLabel(session: Pick<WorkspaceSession, "id" | "title" | "cloud">, t: TFunction): string {
	const name = orchestratorName(session);
	return name ? t("shell.orchestratorNamed", { name }) : t("shell.orchestrator");
}
