package workerqueue

import "testing"

func TestCapacityFull(t *testing.T) {
	for _, tc := range []struct {
		name     string
		c        Capacity
		reserved int
		want     bool
	}{
		{"room left", Capacity{Active: 2, Limit: 3}, 0, false},
		{"a reservation takes the last place", Capacity{Active: 2, Limit: 3}, 1, true},
		{"exactly at the limit", Capacity{Active: 3, Limit: 3}, 0, true},
		{"limit lowered below the running count", Capacity{Active: 5, Limit: 3}, 0, true},
		{"unlimited never fills", Capacity{Active: 50, Unlimited: true}, 10, false},
	} {
		if got := tc.c.Full(tc.reserved); got != tc.want {
			t.Errorf("%s: Full(%d) = %t; want %t", tc.name, tc.reserved, got, tc.want)
		}
	}
}
