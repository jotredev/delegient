import { createFileRoute } from "@tanstack/react-router";
import { PlanningChatView } from "../components/planning/PlanningChatView";

export const Route = createFileRoute("/_shell/projects/$projectId_/planning/chats/$sessionId")({
	component: ChatRoute,
});

function ChatRoute() {
	const { projectId, sessionId } = Route.useParams();
	return <PlanningChatView projectId={projectId} sessionId={sessionId} />;
}
