package domain

// Cost kinds of SessionUsageTotals.
const (
	UsageCostReported   = "reported"
	UsageCostCalculated = "calculated"
	UsageCostNone       = "none"
)

// SessionUsageTotals is the token and cost sum of one session. Cache reads and
// writes are kept apart from uncached input so a caller can show the cache hit
// ratio.
type SessionUsageTotals struct {
	// Requests is how many usage events (model responses) the session recorded.
	Requests            int64
	UncachedInputTokens int64
	CacheReadTokens     int64
	CacheWriteTokens    int64
	OutputTokens        int64
	CostNanos           int64
	// CostKind is "reported" when every event carried provider-reported usage,
	// "calculated" when any event is an AO estimate, "none" when no event is
	// priced.
	CostKind string
}
