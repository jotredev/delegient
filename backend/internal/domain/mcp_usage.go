package domain

import "time"

// How an MCP usage figure was obtained.
const (
	// MCPBasisMeasuredDelta: the tokens are the growth of the model's own
	// reported input between the response before the call and the one after it.
	MCPBasisMeasuredDelta = "measured_delta"
	// MCPBasisSizeEstimate: the tokens are the response size divided by
	// MCPBytesPerToken, because no usable usage data surrounded the call.
	MCPBasisSizeEstimate = "size_estimate"
	// MCPBasisMixed: a server whose calls got both kinds of figure.
	MCPBasisMixed = "mixed"
)

// MCPBytesPerToken is the size-to-tokens ratio of the fallback estimate.
const MCPBytesPerToken = 4

// MCPResponseTokens estimates the tokens a response of the given size takes.
func MCPResponseTokens(bytes int64) int64 {
	if bytes <= 0 {
		return 0
	}
	return (bytes + MCPBytesPerToken - 1) / MCPBytesPerToken
}

// MCPServerUsage is the approximate use of one MCP server in one session. Every
// figure is an estimate; a pointer is nil when it could not be worked out.
type MCPServerUsage struct {
	Server string
	// Uses counts every call recorded for the server, sized or not.
	Uses int
	// SizedCalls is how many calls contributed to the token figures.
	SizedCalls int
	// ResponseBytes is the summed response size of the sized calls.
	ResponseBytes int64
	// InjectedTokens is what the responses added to the context.
	InjectedTokens int64
	// UncachedInput and CacheWrite split InjectedTokens by how the next model
	// response billed it; nil when no response followed the calls.
	UncachedInput *int64
	CacheWrite    *int64
	// CacheRead is what later responses re-read from the cache.
	CacheRead *int64
	// CostNanos is the approximate cost; nil when any needed price is unknown.
	CostNanos *int64
	// CostKind is UsageCostReported or UsageCostCalculated; empty with no cost.
	CostKind string
	Basis    string
}

// MCPCall is the part of a recorded tool call the estimate reads.
type MCPCall struct {
	Kind          string
	Server        string
	Failed        bool
	StartedAt     time.Time
	EndedAt       *time.Time
	ResponseBytes *int64
	InSubagent    bool
}

// MCPUsageEvent is one model response of the session's main agent. A nil token
// count was not reported by the source.
type MCPUsageEvent struct {
	At              time.Time
	UncachedInput   *int64
	CacheRead       *int64
	Output          *int64
	CacheWrite      int64
	InputCostNanos  *int64
	CachedCostNanos *int64
	ReportedByAgent bool
}
