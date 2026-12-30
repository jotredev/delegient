import { createFileRoute } from "@tanstack/react-router";
import { PlanningNewChat } from "../components/planning/PlanningNewChat";

export const Route = createFileRoute("/_shell/projects/$projectId_/planning/new")({
	component: NewChatRoute,
});

function NewChatRoute() {
	const { projectId } = Route.useParams();
	return <PlanningNewChat projectId={projectId} />;
}
