import { createFileRoute } from "@tanstack/react-router";
import { IdeasWall } from "../components/planning/IdeasWall";

export const Route = createFileRoute("/_shell/projects/$projectId_/planning/")({
	component: IdeasRoute,
});

function IdeasRoute() {
	const { projectId } = Route.useParams();
	return <IdeasWall projectId={projectId} />;
}
