import { useTranslation } from "react-i18next";
import { cn } from "../../lib/utils";

/**
 * Why a failed pass may have given up: the commands it was denied. The count is the real total; the labels are
 * the distinct kinds recorded, a capped list, so the text never presents them as every command.
 */
export function ReviewerDenials({ denied, id, className }: {
	denied: { count: number; labels: string[] };
	id?: string;
	className?: string;
}) {
	const { t } = useTranslation();
	// «other» is the daemon's bucket for every command it does not name; the rest are program names.
	const labels = denied.labels.map((label) => (label === "other" ? t("workflow.reviewer.denied.other") : label));
	return (
		<p className={cn("[overflow-wrap:anywhere]", className)} data-testid="reviewer-denials" id={id}>
			<span className="block">{t("workflow.reviewer.denied.count", { count: denied.count })}</span>
			{labels.length > 0 ? <span className="block">{t("workflow.reviewer.denied.kinds", { kinds: labels.join(", ") })}</span> : null}
		</p>
	);
}
