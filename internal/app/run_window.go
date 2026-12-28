package app

import (
	"fmt"
	"strings"
	"time"
)

// RunWindowState is the evaluated daily running window for a fixed-cycle
// （联合换班） rotation group. All clock math is Beijing time (UTC+8).
//
// Semantics (window enabled, start != end):
//   - Inside [start, end): only the duty member for WindowDate runs.
//   - Outside: every member is stopped and must not be pulled back up.
//   - Cross-midnight windows (start > end, e.g. 10:00-02:30) belong to the
//     Beijing date on which they start; the post-midnight part keeps the
//     previous date's duty member.
//   - Duty rotates once per window date: members[(anchorIndex +
//     daysBetween(anchorDate, windowDate)) mod len(members)], where
//     anchorIndex is the current position of RunWindowAnchorAccountID.
//     The anchor is persisted in the plan, so restarts never flip duty.
//   - NextBoundary is the next start (outside) or end (inside) instant.
type RunWindowState struct {
	Enabled       bool
	Inside        bool
	Start         string
	End           string
	WindowDate    string // Beijing date (YYYY-MM-DD) the current/next window starts
	NextBoundary  time.Time
	DutyAccountID int64
}

// ValidateRunWindow checks the user-facing window configuration.
// Disabled windows keep their start/end values untouched (preserved on save).
func ValidateRunWindow(enabled bool, start, end string) error {
	if !enabled {
		return nil
	}
	start = strings.TrimSpace(start)
	end = strings.TrimSpace(end)
	if start == "" || end == "" {
		return fmt.Errorf("运行窗口需同时填写开始与结束时间")
	}
	sm, err := ParseClockMinutes(start, false)
	if err != nil {
		return fmt.Errorf("运行窗口开始时间无效: %w", err)
	}
	em, err := ParseClockMinutes(end, true)
	if err != nil {
		return fmt.Errorf("运行窗口结束时间无效: %w", err)
	}
	if sm == em {
		return fmt.Errorf("运行窗口开始与结束不能相同（%s）；如需全天运行请关闭运行窗口", start)
	}
	return nil
}

// EvaluateRunWindow evaluates the plan's running window at now.
// members must be the enabled members in duty order. An invalid stored
// configuration (should not happen; save validates) is treated as disabled
// so a corrupt plan can never silently stop every machine.
func EvaluateRunWindow(plan RotationPlan, members []RotationMember, now time.Time) RunWindowState {
	st := RunWindowState{Start: strings.TrimSpace(plan.RunWindowStart), End: strings.TrimSpace(plan.RunWindowEnd)}
	if !plan.RunWindowEnabled || ValidateRunWindow(true, st.Start, st.End) != nil {
		return st
	}
	st.Enabled = true
	sm, _ := ParseClockMinutes(st.Start, false)
	em, _ := ParseClockMinutes(st.End, true)

	bj := BillingNow(now)
	dayBase := time.Date(bj.Year(), bj.Month(), bj.Day(), 0, 0, 0, 0, BeijingLocation)
	cur := bj.Hour()*60 + bj.Minute()

	var windowStartDay time.Time // Beijing date the relevant window starts
	switch {
	case sm < em: // same-day window, e.g. 09:00-17:00 (em may be 1440)
		if cur >= sm && cur < em {
			st.Inside = true
			windowStartDay = dayBase
			st.NextBoundary = dayBase.Add(time.Duration(em) * time.Minute)
		} else if cur < sm {
			windowStartDay = dayBase
			st.NextBoundary = dayBase.Add(time.Duration(sm) * time.Minute)
		} else {
			windowStartDay = dayBase.AddDate(0, 0, 1)
			st.NextBoundary = windowStartDay.Add(time.Duration(sm) * time.Minute)
		}
	default: // cross-midnight, e.g. 10:00-02:30
		if cur >= sm {
			st.Inside = true
			windowStartDay = dayBase
			st.NextBoundary = dayBase.AddDate(0, 0, 1).Add(time.Duration(em) * time.Minute)
		} else if cur < em {
			st.Inside = true
			windowStartDay = dayBase.AddDate(0, 0, -1)
			st.NextBoundary = dayBase.Add(time.Duration(em) * time.Minute)
		} else {
			windowStartDay = dayBase
			st.NextBoundary = dayBase.Add(time.Duration(sm) * time.Minute)
		}
	}
	st.WindowDate = windowStartDay.Format("2006-01-02")
	st.DutyAccountID = RunWindowDutyAccountID(plan, members, windowStartDay)
	return st
}

// RunWindowDutyAccountID returns the duty member for the window starting on
// windowStartDay (a Beijing date). Falls back to the first member when the
// anchor is missing/invalid or the anchor member left the group.
func RunWindowDutyAccountID(plan RotationPlan, members []RotationMember, windowStartDay time.Time) int64 {
	if len(members) == 0 {
		return 0
	}
	anchorIdx := -1
	for i, m := range members {
		if m.AccountID == plan.RunWindowAnchorAccountID && plan.RunWindowAnchorAccountID != 0 {
			anchorIdx = i
			break
		}
	}
	anchorDay, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(plan.RunWindowAnchorDate), BeijingLocation)
	if anchorIdx < 0 || err != nil {
		return members[0].AccountID
	}
	day := time.Date(windowStartDay.Year(), windowStartDay.Month(), windowStartDay.Day(), 0, 0, 0, 0, BeijingLocation)
	days := int(day.Sub(anchorDay).Hours() / 24)
	n := len(members)
	idx := ((anchorIdx+days)%n + n) % n
	return members[idx].AccountID
}
