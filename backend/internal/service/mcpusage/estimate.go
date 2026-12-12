// Package mcpusage estimates how many tokens, and how much money, each MCP
// server cost a session. No agent reports this, so the daemon derives it from
// two facts it already has: the size of every MCP response (never its content)
// and the real usage of every model response around the call.
package mcpusage

import (
	"math"
	"sort"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// perCall is the estimate of one sized MCP call before servers are summed.
type perCall struct {
	server   string
	bytes    int64
	tokens   int64
	measured bool

	// splitKnown is true when a model response followed the call, so the first
	// ingestion could be split into uncached input and cache write.
	splitKnown bool
	uncached   int64
	write      int64

	// readsKnown is true when a response followed the call; reads is what the
	// responses after that one re-read from the cache.
	readsKnown bool
	reads      int64

	costOK   bool
	cost     float64
	reported bool
}

// Estimate returns the approximate use of every MCP server found in calls,
// busiest first. calls must be every call the session's main agent recorded,
// oldest first (any kind: a command in the same turn means the usage growth
// cannot be attributed to MCP responses alone). events are the session's
// main-agent model responses, oldest first.
func Estimate(calls []domain.MCPCall, events []domain.MCPUsageEvent) []domain.MCPServerUsage {
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })

	uses := map[string]int{}
	var sized []int
	for i, c := range calls {
		if c.Kind != domain.ToolCallMCP || c.Server == "" {
			continue
		}
		uses[c.Server]++
		if !c.InSubagent && !c.Failed && c.EndedAt != nil && c.ResponseBytes != nil {
			sized = append(sized, i)
		}
	}

	// Calls that ended before the same model response form one turn: that
	// response is the first to carry their results.
	groups := map[int][]int{}
	for _, i := range sized {
		end := *calls[i].EndedAt
		j := sort.Search(len(events), func(k int) bool { return events[k].At.After(end) })
		groups[j] = append(groups[j], i)
	}

	byServer := map[string][]perCall{}
	for j, members := range groups {
		for _, pc := range estimateTurn(calls, events, j, members) {
			byServer[pc.server] = append(byServer[pc.server], pc)
		}
	}

	out := make([]domain.MCPServerUsage, 0, len(uses))
	for server, n := range uses {
		out = append(out, summarize(server, n, byServer[server]))
	}
	sort.Slice(out, func(a, b int) bool {
		wa, wb := weight(out[a]), weight(out[b])
		if wa != wb {
			return wa > wb
		}
		return out[a].Server < out[b].Server
	})
	return out
}

func weight(u domain.MCPServerUsage) int64 {
	w := u.InjectedTokens
	if u.CacheRead != nil {
		w += *u.CacheRead
	}
	return w
}

// estimateTurn works out the calls whose results first reached the model in
// events[j] (j == len(events) when no response followed them).
func estimateTurn(calls []domain.MCPCall, events []domain.MCPUsageEvent, j int, members []int) []perCall {
	out := make([]perCall, 0, len(members))
	tokens := make([]int64, len(members))
	measured := measuredDelta(calls, events, j, members)
	if measured > 0 {
		var total int64
		for _, i := range members {
			total += *calls[i].ResponseBytes
		}
		var given int64
		for n, i := range members {
			share := measured / int64(len(members))
			if total > 0 {
				share = int64(math.Round(float64(measured) * float64(*calls[i].ResponseBytes) / float64(total)))
			}
			if n == len(members)-1 {
				share = measured - given
			}
			if share < 0 {
				share = 0
			}
			tokens[n], given = share, given+share
		}
	} else {
		for n, i := range members {
			tokens[n] = domain.MCPResponseTokens(*calls[i].ResponseBytes)
		}
	}
	for n, i := range members {
		pc := perCall{server: calls[i].Server, bytes: *calls[i].ResponseBytes, tokens: tokens[n], measured: measured > 0}
		priceCall(&pc, events, j)
		out = append(out, pc)
	}
	return out
}

// measuredDelta returns the context growth the turn's MCP responses caused, or
// 0 when it cannot be attributed to them: no response before or after, a source
// that gave no token counts, another call in the same turn, or no growth.
func measuredDelta(calls []domain.MCPCall, events []domain.MCPUsageEvent, j int, members []int) int64 {
	if j == 0 || j >= len(events) {
		return 0
	}
	before, after := events[j-1], events[j]
	if before.UncachedInput == nil || before.CacheRead == nil || before.Output == nil ||
		after.UncachedInput == nil || after.CacheRead == nil {
		return 0
	}
	inGroup := map[int]bool{}
	for _, i := range members {
		inGroup[i] = true
		if calls[i].StartedAt.Before(before.At) {
			// The call began before the response it should follow: the
			// timestamps do not line up, so the delta cannot be trusted.
			return 0
		}
	}
	for i, c := range calls {
		if inGroup[i] || c.InSubagent {
			continue
		}
		if c.StartedAt.Before(after.At) && (c.EndedAt == nil || c.EndedAt.After(before.At)) {
			return 0
		}
	}
	delta := (*after.UncachedInput + *after.CacheRead) - (*before.UncachedInput + *before.CacheRead) - *before.Output
	if delta <= 0 {
		return 0
	}
	return delta
}

// priceCall splits the call's tokens across the first response that carried
// them and the later ones that re-read them from the cache, and prices them at
// those responses' own rates, so the cost follows the pricing the session usage
// already applied.
func priceCall(pc *perCall, events []domain.MCPUsageEvent, j int) {
	if j >= len(events) {
		return
	}
	first := events[j]
	pc.readsKnown = true
	pc.reported = first.ReportedByAgent
	var uncached int64
	if first.UncachedInput != nil {
		uncached = *first.UncachedInput
	}
	if uncached > 0 {
		pc.splitKnown = true
		take := min(pc.tokens, uncached)
		pc.write = int64(math.Round(float64(pc.tokens) * float64(min(first.CacheWrite, uncached)) / float64(uncached)))
		pc.uncached = pc.tokens - pc.write
		if first.InputCostNanos != nil {
			pc.cost = float64(*first.InputCostNanos) * float64(take) / float64(uncached)
			pc.costOK = true
		}
	}

	prevInput := inputOf(first)
	for k := j + 1; k < len(events); k++ {
		e := events[k]
		in, ok := inputKnown(e)
		if !ok || (prevInput >= 0 && in < prevInput) {
			// Unknown usage, or the context shrank: a compaction or reset, after
			// which the result is no longer re-read.
			break
		}
		prevInput = in
		read := min(pc.tokens, *e.CacheRead)
		if read <= 0 {
			continue
		}
		pc.reads += read
		pc.reported = pc.reported && e.ReportedByAgent
		if e.CachedCostNanos == nil || *e.CacheRead == 0 {
			pc.costOK = false
			continue
		}
		if pc.costOK {
			pc.cost += float64(*e.CachedCostNanos) * float64(read) / float64(*e.CacheRead)
		}
	}
}

func inputKnown(e domain.MCPUsageEvent) (int64, bool) {
	if e.UncachedInput == nil || e.CacheRead == nil {
		return 0, false
	}
	return *e.UncachedInput + *e.CacheRead, true
}

func inputOf(e domain.MCPUsageEvent) int64 {
	if in, ok := inputKnown(e); ok {
		return in
	}
	return -1
}

func summarize(server string, uses int, calls []perCall) domain.MCPServerUsage {
	u := domain.MCPServerUsage{Server: server, Uses: uses, SizedCalls: len(calls)}
	if len(calls) == 0 {
		return u
	}
	splitAll, readsAll, costAll, reportedAll := true, true, true, true
	var uncached, write, reads int64
	var cost float64
	measured, estimated := false, false
	for _, c := range calls {
		u.ResponseBytes += c.bytes
		u.InjectedTokens += c.tokens
		if c.measured {
			measured = true
		} else {
			estimated = true
		}
		splitAll = splitAll && c.splitKnown
		readsAll = readsAll && c.readsKnown
		costAll = costAll && c.costOK
		reportedAll = reportedAll && c.reported
		uncached += c.uncached
		write += c.write
		reads += c.reads
		cost += c.cost
	}
	switch {
	case measured && estimated:
		u.Basis = domain.MCPBasisMixed
	case measured:
		u.Basis = domain.MCPBasisMeasuredDelta
	default:
		u.Basis = domain.MCPBasisSizeEstimate
	}
	if splitAll {
		u.UncachedInput, u.CacheWrite = &uncached, &write
	}
	if readsAll {
		u.CacheRead = &reads
	}
	if costAll {
		nanos := int64(math.Round(cost))
		u.CostNanos = &nanos
		u.CostKind = domain.UsageCostCalculated
		if reportedAll {
			u.CostKind = domain.UsageCostReported
		}
	}
	return u
}
