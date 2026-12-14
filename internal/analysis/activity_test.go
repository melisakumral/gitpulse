package analysis

import (
	"testing"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

func TestActivitiesWeeks(t *testing.T) {
	cs := []gitlog.Commit{
		mk("b@example.com", 20, fc("x", 5, 5)), // Sunday of week 3 (2026-03-22)
		mk("a@example.com", 1, fc("x", 1, 0)),  // Tuesday week 1
		mk("b@example.com", 0, fc("x", 2, 0)),  // Monday week 1
	}
	a := Activities(cs)
	if len(a.Weeks) != 3 {
		t.Fatalf("weeks: %+v", a.Weeks)
	}
	w := a.Weeks
	if w[0].Start != "2026-03-02" || w[0].Commits != 2 || w[0].Authors != 2 || w[0].Churn != 3 {
		t.Errorf("week 1: %+v", w[0])
	}
	if w[1].Commits != 0 || w[2].Start != "2026-03-16" || w[2].Commits != 1 {
		t.Errorf("gap and last week: %+v %+v", w[1], w[2])
	}
	if a.Weekdays[0] != 1 || a.Weekdays[1] != 1 || a.Weekdays[6] != 1 {
		t.Errorf("weekdays: %v", a.Weekdays)
	}
	if a.Hours[10] != 3 || a.Punchcard[6][10] != 1 {
		t.Errorf("hours %v punchcard sunday %v", a.Hours[10], a.Punchcard[6])
	}
}

func TestActivitiesAuthorLocalTime(t *testing.T) {
	// 23:30 on Monday in UTC-5 is Tuesday 04:30 in UTC; the author's
	// Monday evening is what counts.
	loc := time.FixedZone("UTC-5", -5*3600)
	c := gitlog.Commit{Email: "a@example.com", When: time.Date(2026, 3, 2, 23, 30, 0, 0, loc)}
	a := Activities([]gitlog.Commit{c})
	if a.Punchcard[0][23] != 1 {
		t.Errorf("punchcard: monday=%v tuesday=%v", a.Punchcard[0], a.Punchcard[1])
	}
}

func TestActivitiesEmpty(t *testing.T) {
	a := Activities(nil)
	if a.Weeks == nil || len(a.Weeks) != 0 {
		t.Errorf("weeks: %#v", a.Weeks)
	}
}

func TestAgeBuckets(t *testing.T) {
	fs := []FileStat{
		{AgeDays: 5, IdleDays: 1},
		{AgeDays: 45, IdleDays: 40},
		{AgeDays: 400, IdleDays: 200},
		{AgeDays: 400, IdleDays: 400, Gone: true},
	}
	ages := AgeBuckets(fs, false)
	want := []int{1, 1, 0, 0, 1}
	for i, b := range ages {
		if b.Files != want[i] {
			t.Errorf("age bucket %s = %d, want %d", b.Label, b.Files, want[i])
		}
	}
	idle := AgeBuckets(fs, true)
	if idle[0].Files != 1 || idle[1].Files != 1 || idle[3].Files != 1 || idle[4].Files != 0 {
		t.Errorf("idle: %+v", idle)
	}
}
