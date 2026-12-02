import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ProjectBoardEmpty } from "./BoardEmptyStates";

describe("ProjectBoardEmpty", () => {
	it("invites a first task while the project has no orchestrator yet", () => {
		render(<ProjectBoardEmpty actions={null} />);
		expect(screen.getByRole("heading", { name: "No worker sessions yet" })).toBeInTheDocument();
	});

	it("says the orchestrator already has a conversation once it exists", () => {
		// The board lists workers only, so an empty board must not read as an empty project.
		render(<ProjectBoardEmpty actions={null} orchestratorStarted />);
		expect(screen.getByRole("heading", { name: "No workers in this project yet" })).toBeInTheDocument();
		expect(screen.getByText(/The orchestrator already has a conversation/)).toBeInTheDocument();
	});
});
