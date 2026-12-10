import { useState } from "react";

/** A callback ref that remembers its element: tokens scoped to a subtree resolve from there once it exists. */
export function useChartScope() {
	return useState<HTMLDivElement | null>(null);
}
