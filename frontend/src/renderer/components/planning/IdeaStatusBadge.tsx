import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import { IDEA_STATUS, type IdeaStatus } from "./presentation";

export function IdeaStatusBadge({ status }: { status: IdeaStatus }) {
	const { t } = useTranslation();
	const { label, tone, Icon, spin } = IDEA_STATUS[status];
	return (
		<span className={cn("inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium", tone)}>
			{Icon ? <Icon aria-hidden="true" className={cn(spin && "animate-spin motion-reduce:animate-none")} /> : <span aria-hidden="true" className="size-1.5 rounded-full bg-current" />}
			{t(label)}
		</span>
	);
}
