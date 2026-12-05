import { useEffect, useId, useRef, useState } from "react";
import { AlertTriangle, CircleArrowUp } from "@/components/app-icons";
import { useTranslation } from "react-i18next";
import { aoBridge } from "../lib/bridge";
import { parseNightlyVersion } from "../lib/build-channel";
import { sessionsAtRiskFromInstall } from "../lib/update-install-risk";
import { useUpdateStatus } from "../hooks/useUpdateStatus";
import { useWorkspaceQuery } from "../hooks/useWorkspaceQuery";
import { useUiStore } from "../stores/ui-store";
import { cn } from "../lib/utils";
import { Button } from "./ui/button";
import { DesktopReleaseNotes } from "./DesktopReleaseNotes";
import { displayableUpdateError } from "../../shared/update-error-message";
import { localizedUpdateError } from "../lib/update-error-copy";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogTitle,
	settingsDialogBodyClass,
	settingsDialogContentClass,
	settingsDialogFooterClass,
	settingsDialogHeaderClass,
} from "./ui/dialog";

/**
 * Confirmation for restarting into a staged build.
 *
 * The sidebar row and the Settings button used to call updates.install()
 * straight through, so a single click quit the app. That is fine for the
 * sessions that survive a quit and destructive for the ones that do not, and
 * the user had no way to tell which they had. This shows what the build
 * contains and names the sessions that would actually lose a turn.
 */
export function RestartToUpdateDialog() {
	const open = useUiStore((state) => state.updateInstallPromptOpen);
	// Gate before any other hook runs. This is mounted for the whole shell's
	// lifetime but visible almost never, and the body below subscribes to the
	// update-status channel and reads the workspace list — neither is worth
	// paying for on every shell mount, and both would couple every shell test
	// to bridge mocks it has no reason to provide.
	if (!open) return null;
	return <RestartToUpdateDialogBody />;
}

function RestartToUpdateDialogBody() {
	const { t, i18n } = useTranslation();
	const close = useUiStore((state) => state.closeUpdateInstallPrompt);
	const status = useUpdateStatus(undefined, true);
	const workspace = useWorkspaceQuery();
	const risksHeading = useId();
	const notesHeading = useId();
	const cancelRef = useRef<HTMLButtonElement>(null);

	const [pending, setPending] = useState(false);
	const [targetChanged, setTargetChanged] = useState(false);
	const [failureDetail, setFailureDetail] = useState<string | null>(null);
	const installing = useRef(false);
	const installStartedStatus = useRef(status);
	const mounted = useRef(true);
	// Keep the confirmed build details visible when preparation emits a status
	// without release metadata (for example a download progress event).
	const [confirmedBuild, setConfirmedBuild] = useState<{
		version?: string;
		releaseNotes?: string;
	} | null>(null);
	useEffect(() => {
		mounted.current = true;
		return () => {
			mounted.current = false;
		};
	}, []);

	// The rejection crosses IPC as English text. When the broadcast status
	// describes the same failure, show its localized sentence instead (#5755).
	const failureText = failureDetail && status.state === "error" && status.message === failureDetail
		? localizedUpdateError(status.message, status.errorInfo, failureDetail, t)
		: failureDetail;
	const version = confirmedBuild?.version ?? status.staged?.version ?? status.version;
	// The top-level notes follow status.version, which can be a newer build
	// downloading over the staged one; the staged build's own notes ride on
	// status.staged.
	const releaseNotes = confirmedBuild
		? confirmedBuild.releaseNotes
		: status.staged?.releaseNotes ?? (status.version === version ? status.releaseNotes : undefined);
	const nightly = parseNightlyVersion(version);
	const buildLabel = nightly
		? t("shell.nightlyBuild", {
				version: nightly.base,
				date: new Intl.DateTimeFormat(i18n.resolvedLanguage ?? i18n.language, {
					month: "short",
					day: "numeric",
				}).format(nightly.builtAt),
			})
		: version
			? `v${version}`
			: null;

	const atRisk = sessionsAtRiskFromInstall(
		(workspace.data ?? []).flatMap((project) => project.sessions),
	);

	const hasFailed = failureDetail !== null;
	// Native staging can finish after the watchdog rejected the install request.
	// A fresh ready status for the displayed target restores explicit install
	// confirmation instead of leaving a recovered update behind a relaunch action.
	useEffect(() => {
		if (
			status !== installStartedStatus.current &&
			status.state === "downloaded" && status.staged?.ready !== false &&
			(status.staged?.version ?? status.version) === version && !pending
		) {
			setFailureDetail(null);
		}
	}, [status, pending, version]);

	// Start a fresh process when native staging has not recovered.
	const retry = async () => {
		if (installing.current) return;
		installing.current = true;
		setPending(true);
		try {
			await aoBridge.updates.relaunch();
		} catch {
			// Relaunch quits this process; a rejection means it didn't, and there
			// is nothing further to do here.
			installing.current = false;
			if (mounted.current) setPending(false);
		}
	};

	const confirm = async () => {
		// A ref guards same-turn clicks before React commits the disabled state.
		if (installing.current || !version) return;
		installing.current = true;
		installStartedStatus.current = status;
		setConfirmedBuild({ version, releaseNotes });
		setPending(true);
		setFailureDetail(null);
		try {
			const result = await aoBridge.updates.install(version);
			if (result?.state === "confirmation-required") {
				if (mounted.current) {
					setConfirmedBuild({ version: result.version, releaseNotes: result.releaseNotes });
					setTargetChanged(true);
				}
				return;
			}
			if (mounted.current) close();
		} catch (error) {
			if (mounted.current) {
				// Electron wraps IPC rejections with transport details. Keep the
				// actionable main-process message, rendered as plain text, and drop
				// an updater dump (overlong text counts, as in Settings) in favor of
				// the heading alone (#5755).
				setFailureDetail(error instanceof Error
					? displayableUpdateError(error.message.replace(/^Error invoking remote method ['"][^'"]+['"]: (?:Error: )?/, "").trim(), "")
					: "");
			}
		} finally {
			installing.current = false;
			if (mounted.current) setPending(false);
		}
	};

	return (
		<Dialog open onOpenChange={(next) => !next && !installing.current && close()}>
			<DialogContent
				className={settingsDialogContentClass}
				data-testid="restart-to-update-dialog"
				showCloseButton={!pending}
				onOpenAutoFocus={(event) => {
					if (!cancelRef.current) return;
					event.preventDefault();
					cancelRef.current.focus();
				}}
				onEscapeKeyDown={(event) => {
					if (installing.current) event.preventDefault();
				}}
				onInteractOutside={(event) => {
					if (installing.current) event.preventDefault();
				}}
			>
				<div className={cn(settingsDialogHeaderClass, "flex-row items-center gap-3 pb-3 pr-12")}>
					<span className="grid size-10 shrink-0 place-items-center rounded-(--radius-control) bg-(--card) text-foreground">
						<CircleArrowUp aria-hidden="true" className="size-5" />
					</span>
					<div className="flex min-w-0 flex-col gap-0.5">
						<DialogTitle className="text-base font-medium leading-tight">{t("update.restart.title")}</DialogTitle>
						{buildLabel && <DialogDescription className="break-words text-control tabular-nums">{buildLabel}</DialogDescription>}
					</div>
				</div>

				<div className={cn(settingsDialogBodyClass, "gap-3 py-2")}>
					{targetChanged && (
						<p role="status" className="m-0 rounded-(--radius-control) bg-(--card) px-3 py-2.5 text-sm text-settings-label">
							{t("update.restart.targetChanged")}
						</p>
					)}
					{failureDetail !== null && (
						<div role="alert" className="space-y-1 rounded-(--radius-control) bg-destructive/10 px-3 py-2.5 text-sm text-destructive">
							<p>{t("update.restart.prepareFailed")}</p>
							{failureDetail && <p className="whitespace-pre-line break-words">{failureText}</p>}
						</div>
					)}
					{(workspace.isError || !workspace.data) && (
						<p role="status" className="m-0 flex items-start gap-2 rounded-(--radius-control) bg-warning/10 px-3 py-2.5 text-sm leading-5 text-settings-label">
							<AlertTriangle aria-hidden="true" className="mt-0.5 size-icon-sm shrink-0 text-warning" />
							{t("update.restart.unknownWorkers", { defaultValue: "Current worker state could not be confirmed. Installing restarts Delegient and may interrupt current tasks." })}
						</p>
					)}
					{atRisk.length > 0 && (
						<section
							aria-labelledby={risksHeading}
							className="rounded-(--radius-group) bg-warning/10 p-4"
							data-testid="restart-sessions-warning"
						>
							<h3 className="flex items-start gap-2 text-sm font-medium leading-5 text-foreground" id={risksHeading}>
								<AlertTriangle className="mt-0.5 size-icon-sm shrink-0 text-warning" aria-hidden="true" />
								<span className="min-w-0">
									{t("update.restart.sessionsTitle", { count: atRisk.length })}
								</span>
							</h3>
							<ul className="mt-2 list-disc space-y-1 pl-6 marker:text-warning">
								{atRisk.map((session) => (
									<li key={session.id} className="text-control leading-5 text-settings-label [overflow-wrap:anywhere]">
										{session.workspaceName} · {session.title}
									</li>
								))}
							</ul>
							<p className="mt-2 text-control leading-5 text-settings-muted">
								{t("update.restart.sessionsBody")}
							</p>
						</section>
					)}

					<section aria-labelledby={notesHeading} className="flex flex-col gap-2 rounded-(--radius-group) bg-(--card) p-4">
						<h3 className="text-sm font-medium leading-5 text-foreground" id={notesHeading}>
							{t("update.restart.whatsNew")}
						</h3>
						{releaseNotes ? (
							<DesktopReleaseNotes
								notes={releaseNotes}
								textClassName="min-w-0 text-pretty text-sm leading-6 text-settings-label [overflow-wrap:anywhere]"
							/>
						) : (
							<p className="text-sm leading-5 text-settings-muted">{t("update.restart.noNotes")}</p>
						)}
					</section>
				</div>

				<div className={cn(settingsDialogFooterClass, "justify-between gap-x-5 gap-y-3 py-4")}>
					{/* On failure the main process turns off install-on-quit, so hide
					    this line rather than contradict the error above. */}
					{failureDetail === null && (
						<p className="m-0 min-w-0 flex-[1_1_11rem] text-xs leading-4 text-settings-muted">{t("update.restart.installsOnQuit")}</p>
					)}
					<div className="ml-auto flex min-w-0 flex-wrap items-center justify-end gap-2">
						<Button type="button" variant="secondary" size="sm" onClick={close} disabled={pending} ref={cancelRef}>
							{t("confirm.cancel")}
						</Button>
						<Button
							type="button"
							variant="primary"
							size="sm"
							onClick={hasFailed ? retry : confirm}
							disabled={pending || (!hasFailed && !version)}
						>
							{pending
								? t("update.restart.preparing")
								: hasFailed
									? t("update.restart.retry")
									: t("update.restart.confirm")}
						</Button>
					</div>
				</div>
			</DialogContent>
		</Dialog>
	);
}
