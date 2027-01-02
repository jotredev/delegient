package lifecycle

// The closing instruction of each feedback notice sent to a worker.
const (
	ciFixInstruction      = "Fix the issues and push again."
	commentFixInstruction = "Address each comment and push fixes. Use the thread ID to resolve each thread directly after pushing when available."
	changesFixInstruction = "Address the requested changes and push."
)
