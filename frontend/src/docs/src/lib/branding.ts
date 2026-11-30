export function visibleProductName(text: string): string {
  return text.replaceAll("Agent Orchestrator", "Delegient").replace(/\bAO\b/g, "Delegient");
}
