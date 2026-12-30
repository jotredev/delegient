import { useTranslation } from "react-i18next";

export function IdeasWall(_: { projectId: string }) {
	const { t } = useTranslation();
	return <h1 className="p-3.5 text-body text-foreground">{t("planning.panel.title")}</h1>;
}
