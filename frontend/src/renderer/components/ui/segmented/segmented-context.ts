import * as React from "react";
import { AoError } from "../../../../../../packages/shared/telemetry/ao-error";
import type { SegmentedContextValue } from "./types";

// Shares the display mode and the chosen value with the options; null outside a `Segmented`.
export const SegmentedContext = React.createContext<SegmentedContextValue | null>(null);

/** Reads the selector's context, failing early when an option is used outside a `Segmented`. */
export function useSegmentedContext(): SegmentedContextValue {
	const context = React.useContext(SegmentedContext);
	if (!context) {
		throw new AoError("SEGMENTED_ITEM_OUTSIDE_GROUP", "SegmentedItem must be used inside Segmented.");
	}
	return context;
}
