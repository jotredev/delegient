import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { SessionsBoard } from "../components/SessionsBoard";
import { useWorkspaceQuery } from "../hooks/useWorkspaceQuery";
import { useCloudGate } from "../hooks/useCloudGate";

export const Route = createFileRoute("/_shell/projects/$projectId")({
	component: ProjectBoardRoute,
});

function ProjectBoardRoute() {
	const { projectId } = Route.useParams();
	const navigate = useNavigate();
	const { cloudEnabled } = useCloudGate();
	const workspaces = useWorkspaceQuery();
	const localProjectExists = workspaces.data?.some((workspace) => workspace.id === projectId);
	useEffect(() => {
		if (!cloudEnabled && workspaces.isSuccess && !localProjectExists) void navigate({ to: "/", replace: true });
	}, [cloudEnabled, localProjectExists, navigate, workspaces.isSuccess]);
	return <SessionsBoard projectId={projectId} />;
}
