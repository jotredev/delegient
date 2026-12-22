import { createContext } from "react";

/** Whether the Workflow tab is on screen; it stays mounted while hidden. */
export const WorkflowActiveContext = createContext(true);
