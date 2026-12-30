import { useTranslation } from "react-i18next";

export function PlanningChatView(_: { projectId: string; sessionId: string }) {
	const { t } = useTranslation();
	return <h1 className="p-3.5 text-body text-foreground">{t("planning.chat.title")}</h1>;
}
