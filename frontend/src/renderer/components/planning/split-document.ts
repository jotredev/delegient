/**
 * The daemon composes a document as the stored body with its pending questions
 * in a section of their own. This takes that section back out, so the screen can
 * draw it as questions to answer while keeping it in the same place.
 */
export type SplitDocument = { before: string; heading: string; after: string };

export function splitDocument(body: string, document: string): SplitDocument {
	const trimmed = body.replace(/\n+$/, "");
	const whole = { before: body, heading: "", after: "" };
	if (document === (trimmed ? `${trimmed}\n` : "")) return whole;
	// The longest shared start that ends on a line boundary before the section.
	let at = 0;
	while (at < trimmed.length && trimmed[at] === document[at]) at++;
	// Both the section and a closing heading start with "## ", so back up to the line.
	if (at < trimmed.length) at = trimmed.lastIndexOf("\n", at - 1) + 1;
	const rest = document.slice(at).replace(/^\n+/, "");
	const heading = rest.split("\n", 1)[0];
	if (!heading.startsWith("## ")) return whole;
	return { before: trimmed.slice(0, at), heading, after: trimmed.slice(at) };
}
