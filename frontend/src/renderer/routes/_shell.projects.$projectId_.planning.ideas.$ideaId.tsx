import { createFileRoute } from "@tanstack/react-router";
import { IdeaDocumentView } from "../components/planning/IdeaDocumentView";

export const Route = createFileRoute("/_shell/projects/$projectId_/planning/ideas/$ideaId")({
	component: IdeaRoute,
});

function IdeaRoute() {
	const { projectId, ideaId } = Route.useParams();
	return <IdeaDocumentView projectId={projectId} ideaId={ideaId} />;
}
