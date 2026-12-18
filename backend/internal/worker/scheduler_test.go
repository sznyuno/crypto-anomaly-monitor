package worker

import (
	"testing"
	"time"
)

func TestNextCollection(t *testing.T) {
	base := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	local := time.FixedZone("UTC+7", 7*3600)
	for _, tt := range []struct {
		elapsed        time.Duration
		interval, want int
	}{
		{0, 20, 2},
		{2*time.Second - time.Nanosecond, 20, 2},
		{2 * time.Second, 20, 22},
		{13 * time.Second, 20, 22},
		{25 * time.Second, 20, 42}, // a slow cycle missed :22
		{42 * time.Second, 20, 62},
		{59 * time.Second, 20, 62},
		{63 * time.Second, 20, 82},
		{14 * time.Second, 15, 17},
	} {
		now := base.Add(tt.elapsed).In(local)
		got := nextCollection(now, time.Duration(tt.interval)*time.Second)
		want := base.Add(time.Duration(tt.want) * time.Second)
		if got != want {
			t.Errorf("after %v with interval %ds: got %v, want %v", now, tt.interval, got, want)
		}
	}
}
