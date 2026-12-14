// Package workerqueue enforces a project's worker limit: it decides whether a
// spawn starts now or waits in the project's queue, and starts queued spawns
// when a place or their dependencies free up.
package workerqueue

// Capacity is how many workers of a project hold a place against its limit.
type Capacity struct {
	Active    int
	Limit     int
	Unlimited bool
}

// Full reports whether no place is left once reserved in-flight starts count.
func (c Capacity) Full(reserved int) bool {
	return !c.Unlimited && c.Active+reserved >= c.Limit
}
