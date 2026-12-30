import { useTranslation } from "react-i18next";

export function IdeaDocumentView(_: { projectId: string; ideaId: string }) {
	const { t } = useTranslation();
	return <h1 className="p-3.5 text-body text-foreground">{t("planning.chat.document")}</h1>;
}
