import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ArrowRight, FlaskConical, Folder, Route, ScanSearch, Smartphone, WandSparkles, Tag } from "@/components/app-icons";
import type { MessageKey } from "../../i18n";
import { agentModelsQueryOptions } from "../../hooks/useAgentModelsQuery";
import { useAgentReadinessQuery } from "../../hooks/useAgentReadinessQuery";
import { useOfferedModels } from "../../hooks/useOfferedModels";
import { useWorkspaceQuery } from "../../hooks/useWorkspaceQuery";
import { agentLabel } from "../../lib/agent-options";
import { isReadyAgent } from "../../lib/agent-select-options";
import { apiErrorMessage } from "../../lib/api-client";
import { toWireAttachments } from "../../lib/attachment-uploads";
import { useUiStore } from "../../stores/ui-store";
import type { TurnSettings } from "../../types/conversation";
import type { FileAttachmentPayload } from "../../hooks/useFileAttachments";
import { ChatComposer, type ChatComposerHandle } from "../chat/ChatComposer";
import { TurnSettingsBar } from "../chat/TurnSettingsBar";
import { fetchDevices, isPhone, mobileDevicesQueryKey } from "../settings/MobileDevicesSection";
import { Button } from "../ui/button";
import { Pressable } from "../ui/pressable";
import { useStartPlanningChat } from "./usePlanning";

/** The only agents whose chats can be held read-only. */
const PLANNING_AGENTS = ["claude-code", "codex"];

const SUGGESTIONS = [
	{ Icon: ScanSearch, label: "planning.panel.suggestion.improve", draft: "planning.panel.suggestion.improveDraft" },
	{ Icon: FlaskConical, label: "planning.panel.suggestion.issue", draft: "planning.panel.suggestion.issueDraft" },
	{ Icon: Route, label: "planning.panel.suggestion.problem", draft: "planning.panel.suggestion.problemDraft" },
	{ Icon: WandSparkles, label: "planning.panel.suggestion.question", draft: "planning.panel.suggestion.questionDraft" },
] as const satisfies ReadonlyArray<{ Icon: unknown; label: MessageKey; draft: MessageKey }>;

/** A planning chat that has no session yet: it is created by its first message. */
export function PlanningNewChat({ projectId }: { projectId: string }) {
	const { t, i18n } = useTranslation();
	const navigate = useNavigate();
	const start = useStartPlanningChat(projectId);
	const composer = useRef<ChatComposerHandle | null>(null);
	const project = useWorkspaceQuery().data?.find((workspace) => workspace.id === projectId);
	const readiness = useAgentReadinessQuery();
	const [picked, setPicked] = useState<{ harness?: string; model?: string; effort?: string }>({});
	const [failure, setFailure] = useState<string>();

	const agents = PLANNING_AGENTS.map((id) => {
		const info = readiness.data?.agents.find((agent) => agent.id === id);
		const unavailable = !info || isReadyAgent(info)
			? undefined
			: info.installation.state === "not_installed"
				? t("agentSwitch.notInstalled")
				: info.authentication.state === "unauthorized"
					? t("agentSwitch.notSignedIn")
					: t("agentSelector.needsSetup");
		return { id, label: info?.label ?? agentLabel(id), unavailable };
	});
	const harness = picked.harness ?? agents.find((agent) => !agent.unavailable)?.id ?? PLANNING_AGENTS[0];
	const catalog = useQuery(agentModelsQueryOptions(harness, projectId)).data;
	const { models: offered } = useOfferedModels(harness, catalog?.models, { keep: [picked.model] });
	const models = offered.map((model) => ({
		id: model.id,
		displayName: model.label,
		default: Boolean(model.isDefault),
		efforts: model.efforts,
		defaultEffort: model.defaultEffort,
	}));
	const chosen = models.find((model) => model.id === picked.model) ?? models.find((model) => model.default);
	const settings: TurnSettings = { model: chosen?.id, reasoningEffort: picked.effort ?? chosen?.defaultEffort };

	const send = async (message: string, attachments?: FileAttachmentPayload[]) => {
		setFailure(undefined);
		try {
			const chat = await start.mutateAsync({
				message,
				harness,
				// Only what the person picked: otherwise the agent's own default applies.
				model: picked.model,
				effort: picked.effort,
				locale: i18n.language,
				...(attachments?.length ? { attachments: await toWireAttachments(attachments) } : {}),
			});
			void navigate({ to: "/projects/$projectId/planning/chats/$sessionId", params: { projectId, sessionId: chat.sessionId }, replace: true });
		} catch (error) {
			setFailure(apiErrorMessage(error, t("planning.panel.startFailed")));
			// The composer keeps the draft of a send that failed.
			throw error;
		}
	};

	return (
		<div className="flex min-h-full flex-col items-center justify-center px-4 py-6">
			<div className="flex w-full max-w-2xl flex-col gap-4">
				<div className="text-center">
					<h2 className="text-heading font-medium text-balance text-foreground">{t("planning.panel.welcomeHeading")}</h2>
					<p className="mt-2 text-sm text-balance text-muted-foreground">{t("planning.panel.welcomeDescription")}</p>
				</div>
				<div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
					{SUGGESTIONS.map(({ Icon, label, draft }) => (
						<Pressable
							key={label}
							className="flex min-h-10 items-center gap-2.5 rounded-lg bg-(--group) px-3 py-2 text-sm text-foreground hover:bg-(--list-row-hover) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
							onClick={() => composer.current?.setDraft(t(draft))}
						>
							<Icon aria-hidden="true" className="shrink-0 text-muted-foreground" />
							<span className="min-w-0 flex-1">{t(label)}</span>
							<ArrowRight aria-hidden="true" className="shrink-0 text-muted-foreground" />
						</Pressable>
					))}
				</div>
				<div>
					<div className="relative z-10" data-composer-tray="" data-chat-composer-box="">
						<ChatComposer
							focusRef={composer}
							onSend={send}
							busy={start.isPending}
							holdAttachments
							parkUnsentSends={false}
							emptyPlaceholder={t("planning.panel.composerPlaceholder")}
							settings={
								<>
									<TurnSettingsBar
										models={models}
										settings={settings}
										harness={harness}
										showApprovalMode={false}
										onChange={(next) => setPicked((current) => ({ ...current, model: next.model, effort: next.reasoningEffort }))}
										agentSwitch={{
											projectId,
											agents,
											disabled: start.isPending,
											onPendingChange: (next) => {
												if (next) setPicked({ harness: next.harness, model: next.model, effort: next.effort ?? next.shownEffort });
											},
										}}
									/>
									<span className="shrink-0 px-2 text-sm text-muted-foreground">{t("planning.panel.readOnly")}</span>
								</>
							}
						/>
					</div>
					<div className="chat-composer-tray flex flex-wrap items-center gap-4 text-sm text-muted-foreground">
						<span className="inline-flex min-h-8 min-w-0 items-center gap-1.5 px-2">
							<Folder aria-hidden="true" className="shrink-0" />
							<span className="truncate">{project?.name ?? projectId}</span>
						</span>
						<span className="inline-flex min-h-8 items-center gap-1.5">
							<Tag aria-hidden="true" className="shrink-0" />
							{t("planning.common.title")}
						</span>
						<PhoneConnected />
					</div>
				</div>
				{failure ? <p role="alert" className="text-sm break-words text-destructive">{failure}</p> : null}
			</div>
		</div>
	);
}

/** Shown while a paired phone has the app open, as on the new task page. */
function PhoneConnected() {
	const { t } = useTranslation();
	const openGlobalSettings = useUiStore((state) => state.openGlobalSettings);
	const { data } = useQuery({ queryKey: mobileDevicesQueryKey, queryFn: fetchDevices, refetchInterval: 10_000, retry: false });
	const live = data?.filter((device) => device.live && isPhone(device)) ?? [];
	if (live.length === 0) return null;
	return (
		<Button type="button" variant="quiet" size="sm" className="ml-auto w-fit" onClick={() => openGlobalSettings("mobile")}>
			<Smartphone aria-hidden="true" />
			{t("newTask.phoneConnected", { count: live.length })}
		</Button>
	);
}
