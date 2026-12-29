package lifecycle

import "strings"

// An orchestrator only owns the final PR of an issue, and it coordinates: it
// never fixes. These rewrite the closing instruction of the worker notices.
const (
	ciFixInstruction      = "Fix the issues and push again."
	commentFixInstruction = "Address each comment and push fixes. Use the thread ID to resolve each thread directly after pushing when available."
	changesFixInstruction = "Address the requested changes and push."

	finalPRHandOut = "This is your final PR. Do not fix it yourself: hand each finding to the worker who built that part."
)

// forFinalPR turns a worker notice into one for the orchestrator. Only the last
// occurrence is rewritten, so quoted comments and logs stay as they are.
func forFinalPR(msg string) string {
	for instruction, replacement := range map[string]string{
		ciFixInstruction:      "This is your final PR. Do not fix it yourself: hand the failure to the worker who built the affected part.",
		commentFixInstruction: finalPRHandOut + " Resolve each thread once its correction is merged into the issue branch.",
		changesFixInstruction: finalPRHandOut,
	} {
		if i := strings.LastIndex(msg, instruction); i >= 0 {
			return msg[:i] + replacement + msg[i+len(instruction):]
		}
	}
	return msg
}
