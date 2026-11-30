/** Whether this renderer was built with the Cloud offering explicitly enabled. */
export function cloudBuildEnabled(flag: string | undefined = import.meta.env.VITE_DELEGIENT_CLOUD): boolean {
	return flag === "on";
}
