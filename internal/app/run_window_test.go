package app

import (
	"testing"
	"time"
)

func rwMembers() []RotationMember {
	return []RotationMember{{AccountID: 11}, {AccountID: 22}}
}

func rwPlan(start, end, anchorDate string, anchorID int64) RotationPlan {
	return RotationPlan{
		RunWindowEnabled:         true,
		RunWindowStart:           start,
		RunWindowEnd:             end,
		RunWindowAnchorDate:      anchorDate,
		RunWindowAnchorAccountID: anchorID,
	}
}

func bjTime(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, BeijingLocation)
	if err != nil {
		panic(err)
	}
	return t
}

func TestRunWindowCrossMidnight(t *testing.T) {
	plan := rwPlan("10:00", "02:30", "2026-12-26", 11)
	cases := []struct {
		now        string
		inside     bool
		windowDate string
		duty       int64
		next       string
	}{
		{"2026-12-26 09:59", false, "2026-12-26", 11, "2026-12-26 10:00"},
		{"2026-12-26 10:00", true, "2026-12-26", 11, "2026-12-27 02:30"},
		{"2026-12-26 23:59", true, "2026-12-26", 11, "2026-12-27 02:30"},
		{"2026-12-27 00:00", true, "2026-12-26", 11, "2026-12-27 02:30"},
		{"2026-12-27 02:29", true, "2026-12-26", 11, "2026-12-27 02:30"},
		{"2026-12-27 02:30", false, "2026-12-27", 22, "2026-12-27 10:00"},
		{"2026-12-27 10:00", true, "2026-12-27", 22, "2026-12-28 02:30"},
		{"2026-12-28 10:00", true, "2026-12-28", 11, "2026-12-29 02:30"},
		// Before the anchor date parity still works (restart-stable).
		{"2026-12-25 10:00", true, "2026-12-25", 22, "2026-12-26 02:30"},
	}
	for _, c := range cases {
		st := EvaluateRunWindow(plan, rwMembers(), bjTime(c.now))
		if !st.Enabled || st.Inside != c.inside || st.WindowDate != c.windowDate || st.DutyAccountID != c.duty {
			t.Errorf("%s: got %+v, want inside=%v date=%s duty=%d", c.now, st, c.inside, c.windowDate, c.duty)
		}
		if got := BillingNow(st.NextBoundary).Format("2006-01-02 15:04"); got != c.next {
			t.Errorf("%s: next boundary %s, want %s", c.now, got, c.next)
		}
	}
}

func TestRunWindowSameDay(t *testing.T) {
	plan := rwPlan("09:00", "17:00", "2026-12-26", 22)
	cases := []struct {
		now    string
		inside bool
		duty   int64
		next   string
	}{
		{"2026-12-26 08:59", false, 22, "2026-12-26 09:00"},
		{"2026-12-26 09:00", true, 22, "2026-12-26 17:00"},
		{"2026-12-26 16:59", true, 22, "2026-12-26 17:00"},
		{"2026-12-26 17:00", false, 11, "2026-12-27 09:00"},
		{"2026-12-27 09:00", true, 11, "2026-12-27 17:00"},
	}
	for _, c := range cases {
		st := EvaluateRunWindow(plan, rwMembers(), bjTime(c.now))
		if st.Inside != c.inside || st.DutyAccountID != c.duty {
			t.Errorf("%s: got inside=%v duty=%d, want %v/%d", c.now, st.Inside, st.DutyAccountID, c.inside, c.duty)
		}
		if got := BillingNow(st.NextBoundary).Format("2006-01-02 15:04"); got != c.next {
			t.Errorf("%s: next %s want %s", c.now, got, c.next)
		}
	}
}

func TestRunWindowEndAtMidnight(t *testing.T) {
	plan := rwPlan("10:00", "24:00", "2026-12-26", 11)
	st := EvaluateRunWindow(plan, rwMembers(), bjTime("2026-12-26 23:59"))
	if !st.Inside || st.DutyAccountID != 11 {
		t.Fatalf("23:59 got %+v", st)
	}
	if got := BillingNow(st.NextBoundary).Format("2006-01-02 15:04"); got != "2026-12-27 00:00" {
		t.Fatalf("next %s", got)
	}
	st = EvaluateRunWindow(plan, rwMembers(), bjTime("2026-12-27 00:00"))
	if st.Inside {
		t.Fatalf("00:00 should be outside, got %+v", st)
	}
}

func TestRunWindowDisabledAndInvalid(t *testing.T) {
	plan := rwPlan("10:00", "02:30", "2026-12-26", 11)
	plan.RunWindowEnabled = false
	if st := EvaluateRunWindow(plan, rwMembers(), bjTime("2026-12-26 12:00")); st.Enabled {
		t.Fatal("disabled window must not enable")
	}
	if err := ValidateRunWindow(false, "bad", ""); err != nil {
		t.Fatalf("disabled window values are preserved, not validated: %v", err)
	}
	// Start == end is rejected at save time, never silently always-off.
	if err := ValidateRunWindow(true, "10:00", "10:00"); err == nil {
		t.Fatal("start==end must be rejected")
	}
	if err := ValidateRunWindow(true, "", "02:30"); err == nil {
		t.Fatal("empty start must be rejected")
	}
	if err := ValidateRunWindow(true, "25:00", "02:30"); err == nil {
		t.Fatal("invalid start must be rejected")
	}
	if err := ValidateRunWindow(true, "10:00", "02:30"); err != nil {
		t.Fatal(err)
	}
	// A corrupt stored plan evaluates as disabled (fail-safe: keep running).
	bad := rwPlan("10:00", "10:00", "2026-12-26", 11)
	if st := EvaluateRunWindow(bad, rwMembers(), bjTime("2026-12-26 12:00")); st.Enabled {
		t.Fatal("invalid stored window must evaluate disabled")
	}
}

func TestRunWindowDutyRotationThreeMembers(t *testing.T) {
	members := []RotationMember{{AccountID: 1}, {AccountID: 2}, {AccountID: 3}}
	plan := rwPlan("10:00", "02:30", "2026-12-26", 2)
	want := []int64{2, 3, 1, 2}
	for i, w := range want {
		day := bjTime("2026-12-26 12:00").AddDate(0, 0, i)
		if got := EvaluateRunWindow(plan, members, day).DutyAccountID; got != w {
			t.Errorf("day +%d duty %d want %d", i, got, w)
		}
	}
	// Anchor member removed: fall back to first member, never zero.
	plan.RunWindowAnchorAccountID = 99
	if got := EvaluateRunWindow(plan, members, bjTime("2026-12-26 12:00")).DutyAccountID; got != 1 {
		t.Errorf("missing anchor duty %d want 1", got)
	}
}
