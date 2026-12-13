package domain

import (
	"strings"
	"time"
)

// DeliveredPromptRole is what a delivered prompt is for.
type DeliveredPromptRole string

// Delivered prompt roles.
const (
	// PromptRoleSystem is the standing instructions Delegient composed.
	PromptRoleSystem DeliveredPromptRole = "system"
	// PromptRoleTask is the first task the session received.
	PromptRoleTask DeliveredPromptRole = "task"
	// PromptRoleCorrection is any later message delivered to the agent.
	PromptRoleCorrection DeliveredPromptRole = "correction"
)

// Valid reports whether r is a known role.
func (r DeliveredPromptRole) Valid() bool {
	return r == PromptRoleSystem || r == PromptRoleTask || r == PromptRoleCorrection
}

// DeliveredPromptOrigin says who caused a prompt to be delivered. Empty means
// the origin is not known; it is never guessed.
type DeliveredPromptOrigin string

// Delivered prompt origins.
const (
	PromptOriginUnknown      DeliveredPromptOrigin = ""
	PromptOriginDelegient    DeliveredPromptOrigin = "delegient"
	PromptOriginOrchestrator DeliveredPromptOrigin = "orchestrator"
	PromptOriginReviewer     DeliveredPromptOrigin = "reviewer"
	PromptOriginPerson       DeliveredPromptOrigin = "person"
	PromptOriginAutomation   DeliveredPromptOrigin = "automation"
)

// Valid reports whether o is empty or a known origin.
func (o DeliveredPromptOrigin) Valid() bool {
	switch o {
	case PromptOriginUnknown, PromptOriginDelegient, PromptOriginOrchestrator, PromptOriginReviewer, PromptOriginPerson, PromptOriginAutomation:
		return true
	}
	return false
}

// OriginForCreator maps who created a session onto the origin of its task.
func OriginForCreator(c SessionCreator) DeliveredPromptOrigin {
	switch c {
	case SessionCreatedByUser:
		return PromptOriginPerson
	case SessionCreatedByOrchestrator:
		return PromptOriginOrchestrator
	case SessionCreatedByScheduled, SessionCreatedByAutomation:
		return PromptOriginAutomation
	}
	return PromptOriginUnknown
}

// MaxDeliveredPromptBytes caps one stored prompt.
const MaxDeliveredPromptBytes = 256 << 10

// DeliveredPrompt is one prompt delivered to a session's agent.
type DeliveredPrompt struct {
	ID        int64
	SessionID SessionID
	Role      DeliveredPromptRole
	Origin    DeliveredPromptOrigin
	Text      string
	CreatedAt time.Time
	// ReviewRound is the round of the review run behind a reviewer's
	// correction, numbered as the workflow panels number rounds. 0 means none:
	// any other origin, or a correction delivered before rounds were recorded.
	ReviewRound int
}

// CapDeliveredPrompt trims text to MaxDeliveredPromptBytes on a rune boundary.
func CapDeliveredPrompt(s string) string {
	if len(s) <= MaxDeliveredPromptBytes {
		return s
	}
	return strings.ToValidUTF8(s[:MaxDeliveredPromptBytes], "")
}
