import { createFileRoute, Outlet } from "@tanstack/react-router";
import { PlanningLayout } from "../components/planning/PlanningLayout";

export const Route = createFileRoute("/_shell/projects/$projectId_/planning")({
	component: PlanningRoute,
});

function PlanningRoute() {
	const { projectId } = Route.useParams();
	return (
		<PlanningLayout projectId={projectId}>
			<Outlet />
		</PlanningLayout>
	);
}
