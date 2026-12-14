import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { useRestoreFocusOnClose } from "../hooks/useRestoreFocusOnClose";
import { Button } from "./ui/button";
import { CloseButton } from "./ui/close-button";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogDescription,
	DialogTitle,
	settingsDialogBodyClass,
	settingsDialogContentClass,
	settingsDialogFooterClass,
	settingsDialogHeaderClass,
} from "./ui/dialog";

type WorkerLimitDialogProps = {
	open: boolean;
	active: number;
	limit: number;
	/** A task with attached files cannot wait in the queue. */
	canQueue: boolean;
	onQueue: () => void;
	onStart: () => void;
	onCancel: () => void;
};

/** Asks, when the project's workers fill its limit, whether a task the person starts waits in the queue or starts anyway. */
export function WorkerLimitDialog({ open, active, limit, canQueue, onQueue, onStart, onCancel }: WorkerLimitDialogProps) {
	const { t } = useTranslation();
	const restoreFocusOnClose = useRestoreFocusOnClose(open);
	const queueRef = useRef<HTMLButtonElement>(null);
	const startRef = useRef<HTMLButtonElement>(null);
	return (
		<Dialog open={open} onOpenChange={(next) => { if (!next) onCancel(); }}>
			<DialogContent
				showCloseButton={false}
				className={cn(settingsDialogContentClass, "w-[min(420px,calc(100vw-24px))]")}
				onOpenAutoFocus={(event) => {
					const target = canQueue ? queueRef.current : startRef.current;
					if (!target) return;
					event.preventDefault();
					target.focus();
				}}
				onCloseAutoFocus={restoreFocusOnClose}
			>
				<DialogClose asChild>
					<CloseButton floating tabIndex={-1} aria-label={t("confirm.close")} title={t("confirm.closeEsc")} />
				</DialogClose>
				<div className={cn(settingsDialogHeaderClass, "border-b-0 p-5 pr-12")}>
					<DialogTitle className="settings-dialog-title text-base">{t("workerLimit.dialog.title")}</DialogTitle>
					<DialogDescription asChild>
						<div className="text-control leading-5 text-settings-muted">{t("workerLimit.dialog.body", { active, limit })}</div>
					</DialogDescription>
				</div>
				{!canQueue ? (
					<div className={cn(settingsDialogBodyClass, "px-5 pt-0 pb-3")}>
						<p className="text-caption leading-4 text-settings-muted">{t("workerLimit.dialog.noQueueWithFiles")}</p>
					</div>
				) : null}
				<div className={cn(settingsDialogFooterClass, "gap-2 border-t-0 p-4 pt-1")}>
					<Button ref={startRef} type="button" variant="secondary" onClick={onStart}>
						{t("workerLimit.dialog.startAnyway")}
					</Button>
					<Button ref={queueRef} type="button" variant="primary" disabled={!canQueue} onClick={onQueue}>
						{t("workerLimit.dialog.queue")}
					</Button>
				</div>
			</DialogContent>
		</Dialog>
	);
}
