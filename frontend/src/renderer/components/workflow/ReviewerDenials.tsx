import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "../ui/tooltip";

/**
 * Why a failed pass may have given up: the commands it was denied. The count is the real total; the labels are
 * the distinct kinds recorded, a capped list, so the text never presents them as every command. `compact` (the
 * map card) shows only the count and moves the kinds to its tooltip; the panel shows both.
 */
export function ReviewerDenials({ denied, id, className, compact }: {
	denied: { count: number; labels: string[] };
	id?: string;
	className?: string;
	compact?: boolean;
}) {
	const { t } = useTranslation();
	// «other» is the daemon's bucket for every command it does not name; the rest are program names.
	const labels = denied.labels.map((label) => (label === "other" ? t("workflow.reviewer.denied.other") : label));
	const kinds = labels.length > 0 ? t("workflow.reviewer.denied.kinds", { kinds: labels.join(", ") }) : "";
	if (compact) {
		const line = (
			<p className={cn("[overflow-wrap:anywhere]", kinds && "pointer-events-auto relative z-10 w-fit cursor-default", className)} data-testid="reviewer-denials" id={id}>
				{t("workflow.reviewer.denied.count", { count: denied.count })}
			</p>
		);
		if (!kinds) return line;
		return (
			<Tooltip>
				<TooltipTrigger asChild>{line}</TooltipTrigger>
				<TooltipContent className="max-w-72">{kinds}</TooltipContent>
			</Tooltip>
		);
	}
	return (
		<p className={cn("[overflow-wrap:anywhere]", className)} data-testid="reviewer-denials" id={id}>
			<span className="block">{t("workflow.reviewer.denied.count", { count: denied.count })}</span>
			{kinds ? <span className="block">{kinds}</span> : null}
		</p>
	);
}
