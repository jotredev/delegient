import { ArrowUpRight, ExternalLink, MessageSquarePlus } from "@/components/app-icons";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { isInlineArtifactUrl } from "../../shared/agent-page-url";
import { useArtifactFileChanges } from "../hooks/useArtifactFileChanges";
import { useRestoreFocusOnClose } from "../hooks/useRestoreFocusOnClose";
import { useCloudArtifactAccess, usePinnedArtifactUrl } from "../hooks/useCloudArtifacts";
import { useCloudCp } from "../hooks/useCloudCp";
import { artifactContentUrl } from "../lib/artifact-content-url";
import { useArtifactFrameEscape } from "../lib/artifact-escape";
import { artifactKey, type ArtifactRow } from "../lib/artifacts";
import { LOCAL_HOST } from "../lib/hosts";
import { useNavigateToSession } from "../lib/navigate-to-session";
import { useStartSessionFromArtifact } from "../hooks/useStartSessionFromArtifact";
import { cn } from "../lib/utils";
import { useUiStore } from "../stores/ui-store";
import { useArtifactsViewStore } from "../stores/artifacts-view-store";
import { ArtifactActionsMenu } from "./ArtifactActionsMenu";
import { artifactFileIcon, artifactFormat } from "./artifact-file-icon";
import { ShareArtifactButton, useArtifactShareFile } from "./ShareArtifactPopover";
import { ArtifactFileView } from "./ArtifactFileView";
import { ArtifactFindScope } from "./ArtifactFindScope";
import { ArtifactPageFrame } from "./ArtifactPageFrame";
import { CloudArtifactFrame } from "./CloudArtifactFrame";
import { SharedArtifactFrame } from "./SharedArtifactFrame";
import { PanelMessage, RetryButton } from "./WorkspaceDiffView";
import { Button } from "./ui/button";
import { CloseButton } from "./ui/close-button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle, settingsDialogContentClass } from "./ui/dialog";
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip";

export function ArtifactPreviewModal({ artifact, projectName, onClose }: {
	artifact: ArtifactRow | null;
	projectName: string;
	onClose: () => void;
}) {
	const { t } = useTranslation();
	const navigateToSession = useNavigateToSession();
	const requestWorkspaceFileOpen = useUiStore((state) => state.requestWorkspaceFileOpen);
	const restoreFocusOnClose = useRestoreFocusOnClose(Boolean(artifact));
	const titleRef = useRef<HTMLHeadingElement>(null);
	const [toolbarHost, setToolbarHost] = useState<HTMLDivElement | null>(null);
	// Escape pressed in the previewed page never reaches the dialog's own handler.
	useArtifactFrameEscape(Boolean(artifact), () => titleRef.current?.closest("[role='dialog']") ?? null, onClose);
	const id = artifact ? artifactKey(artifact) : "";
	const pinned = useArtifactsViewStore((state) => state.pinnedArtifactIds.includes(id));
	const togglePinnedArtifact = useArtifactsViewStore((state) => state.togglePinnedArtifact);
	const share = useArtifactShareFile(artifact);
	const startSession = useStartSessionFromArtifact();
	const format = artifact ? artifactFormat(artifact) : undefined;
	const FormatIcon = artifact ? artifactFileIcon(artifact) : null;
	const origin = artifact && [projectName, !artifact.shared && artifact.sessionTitle !== projectName ? artifact.sessionTitle : null].filter(Boolean).join(" · ");
	const openInSession = () => {
		if (!artifact) return;
		onClose();
		// A kept file has no session to open; a new one can start from it.
		if (artifact.kept) {
			void startSession(artifact);
			return;
		}
		requestWorkspaceFileOpen(artifact.sessionId, artifact.path, artifact.hostId, "artifact");
		navigateToSession(artifact.projectId, artifact.sessionId, artifact.hostId ?? LOCAL_HOST);
	};
	return (
		<Dialog open={Boolean(artifact)} onOpenChange={(open) => { if (!open) onClose(); }}>
			{artifact ? (
				<DialogContent
					className={cn(settingsDialogContentClass, "h-[min(52rem,calc(100svh_-_var(--size-toolbar)_-_var(--size-toolbar)_-_var(--space-8)))] max-h-none w-[min(72rem,calc(100vw-var(--space-8)))]")}
					onCloseAutoFocus={restoreFocusOnClose}
					onOpenAutoFocus={(event) => {
						event.preventDefault();
						titleRef.current?.focus();
					}}
					showCloseButton={false}
				>
					<header className="flex shrink-0 items-center gap-2 px-3 py-3 sm:gap-3 sm:px-4">
						{FormatIcon ? (
							<span className="hidden size-10 shrink-0 place-items-center rounded-xl bg-(--segmented) text-muted-foreground sm:grid">
								<FormatIcon aria-hidden="true" className="size-icon-md" />
							</span>
						) : null}
						<div className="grid min-w-0 flex-1 gap-0.5">
							<div className="flex min-w-0 items-center gap-2">
								<DialogTitle className="min-w-0 truncate text-subtitle font-medium leading-tight outline-none" ref={titleRef} tabIndex={-1} title={artifact.path}>{artifact.name}</DialogTitle>
								{format ? <span className="hidden shrink-0 rounded-full bg-(--segmented) px-2 py-0.5 text-caption text-muted-foreground lg:inline">{format}</span> : null}
							</div>
							<DialogDescription className="min-w-0 truncate text-caption" title={origin || undefined}>{origin}</DialogDescription>
						</div>
						{artifact.shared ? (
							// Someone else's link: view only, with its viewer page a click away.
							<div className="relative z-10 flex shrink-0 items-center gap-0.5">
								{artifact.shared.viewerUrl ? (
									<Tooltip>
										<TooltipTrigger asChild>
											<Button asChild aria-label={t("artifacts.openInBrowser")} className="shrink-0" size="icon-sm" variant="quiet">
												<a href={artifact.shared.viewerUrl} rel="noreferrer" target="_blank">
													<ExternalLink aria-hidden="true" className="size-icon-sm" />
												</a>
											</Button>
										</TooltipTrigger>
										<TooltipContent side="bottom">{t("artifacts.openInBrowser")}</TooltipContent>
									</Tooltip>
								) : null}
								<DialogClose asChild>
									<CloseButton aria-label={t("common.close")} className="shrink-0" size="icon-sm" />
								</DialogClose>
							</div>
						) : <div className="relative z-10 flex shrink-0 items-center gap-0.5">
							{share ? <ShareArtifactButton className="transition-none" file={share} iconOnly name={artifact.name} published={Boolean(artifact.shareUrl)} revision={artifact.updatedAt} /> : null}
							<ArtifactActionsMenu
								artifact={artifact}
								hostId={artifact.hostId}
								session={{ id: artifact.sessionId, cloud: artifact.cloud }}
								iconOnly
								verticalDots
								share={share}
								pinInMenu
								pinned={pinned}
								onTogglePin={() => togglePinnedArtifact(id)}
								onDeleted={onClose}
								errorClassName="bottom-auto top-full mb-0 mt-2"
								className="transition-none"
							/>
							<Tooltip>
								<TooltipTrigger asChild>
									<Button aria-label={t(artifact.kept ? "artifacts.startSession" : "artifacts.openInSession")} className="ms-1 shrink-0 px-2.5" onClick={openInSession} size="sm" type="button" variant="secondary">
										{artifact.kept ? <MessageSquarePlus aria-hidden="true" className="size-icon-sm" /> : <ArrowUpRight aria-hidden="true" className="size-icon-sm" />}
										<span className="hidden md:inline">{t(artifact.kept ? "artifacts.startSession" : "artifacts.openInSession")}</span>
									</Button>
								</TooltipTrigger>
								<TooltipContent side="bottom">{t(artifact.kept ? "artifacts.startSession" : "artifacts.openInSession")}</TooltipContent>
							</Tooltip>
							<DialogClose asChild>
								<CloseButton aria-label={t("common.close")} className="shrink-0" size="icon-sm" />
							</DialogClose>
						</div>}
					</header>
					<div className="mx-2 mb-2 flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl bg-(--group) sm:mx-3 sm:mb-3">
						<div ref={setToolbarHost} className="flex shrink-0 justify-end bg-(--group) px-2 py-1 empty:hidden" />
						<div className="min-h-0 flex-1 overflow-hidden">
							<ArtifactFindScope identity={artifactKey(artifact)} enabled={!artifact.cloud && !artifact.shared && (!artifact.hostId || artifact.hostId === LOCAL_HOST)}>
								{artifact.shared
									? <SharedArtifactFrame key={artifactKey(artifact)} linkId={artifact.shared.linkId} title={artifact.name} />
									: <ArtifactPreviewBody artifact={artifact} toolbarHost={toolbarHost} key={artifactKey(artifact)} />}
							</ArtifactFindScope>
						</div>
					</div>
				</DialogContent>
			) : null}
		</Dialog>
	);
}

function ArtifactPreviewBody({ artifact, toolbarHost }: { artifact: ArtifactRow; toolbarHost: HTMLDivElement | null }) {
	const { t } = useTranslation();
	const cloud = Boolean(artifact.cloud);
	const access = useCloudArtifactAccess({ id: artifact.sessionId, cloud: artifact.cloud }, cloud);
	const pinned = usePinnedArtifactUrl(cloud ? access.data : undefined, cloud ? artifact.path : undefined, artifact.updatedAt);
	const { client: cloudClient } = useCloudCp(cloud);
	const page = artifact.kind === "html" && artifact.inlineUrl && isInlineArtifactUrl(artifact.inlineUrl) ? artifact.inlineUrl : undefined;
	const contentUrl = artifactContentUrl(artifact.sessionId, artifact.path, artifact.rawUrl);
	// A file the agent rewrites while it is open shows the new content. The
	// change stream is this computer's daemon's, so a remote host's file is
	// not followed.
	useArtifactFileChanges({ id: artifact.sessionId, cloud: artifact.cloud }, !artifact.hostId);
	if (artifact.cloud) {
		const orgId = artifact.cloud.orgId;
		if (access.isError) return <PanelMessage action={<RetryButton onClick={() => { void access.refetch(); }} />}>{t("artifacts.accessError")}</PanelMessage>;
		if (!pinned.url) return <PanelMessage>{t("files.loading")}</PanelMessage>;
		const accessRefused = () => {
			pinned.repin();
			void access.refetch();
		};
		if (artifact.kind === "html") return <CloudArtifactFrame onAccessRefused={accessRefused} title={artifact.name} url={pinned.url} />;
		return <ArtifactFileView artifactName={artifact.name} artifactRoot={pinned.root} cloud noFeedback={artifact.archived} onAccessRefused={accessRefused} path={artifact.path} rawUrl={pinned.url} readOnly sendMessage={async (message) => { await cloudClient.sendSessionMessage(orgId, artifact.sessionId, { text: message }); }} sessionId={artifact.sessionId} toolbarHost={toolbarHost} />;
	}
	// Another host's page has no inline origin here: it is framed, sandboxed, from its proxy's artifact origin.
	if (artifact.kind === "html" && artifact.hostId && artifact.hostId !== LOCAL_HOST && artifact.rawUrl) {
		return <CloudArtifactFrame key={`${artifact.rawUrl}:${artifact.updatedAt}`} source="host" title={artifact.name} url={artifact.rawUrl} />;
	}
	if (page) {
		return <ArtifactPageFrame className="h-full w-full border-0 bg-background" key={`${page}:${artifact.updatedAt}`} src={page} title={artifact.name} />;
	}
	if (!contentUrl) return <PanelMessage>{t("artifactLink.noPreview")}</PanelMessage>;
	return <ArtifactFileView artifactName={artifact.name} hostId={artifact.hostId} path={artifact.path} rawUrl={artifact.rawUrl} noFeedback={artifact.archived} readOnly sessionId={artifact.sessionId} toolbarHost={toolbarHost} />;
}
