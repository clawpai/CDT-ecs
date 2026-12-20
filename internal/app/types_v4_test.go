package app

import (
	"testing"
	"time"
)

func TestCycleStartForResetDay(t *testing.T) {
	bjt := BeijingLocation
	cases := []struct {
		name     string
		now      time.Time
		resetDay int
		wantTime time.Time
		wantKey  string
	}{
		{
			name:     "default resetDay=0 uses calendar month 1st",
			now:      time.Date(2026, 5, 19, 14, 30, 0, 0, bjt),
			resetDay: 0,
			wantTime: time.Date(2026, 5, 1, 0, 0, 0, 0, bjt),
			wantKey:  "2026-05",
		},
		{
			name:     "resetDay=1 uses calendar month 1st",
			now:      time.Date(2026, 5, 1, 0, 0, 0, 0, bjt),
			resetDay: 1,
			wantTime: time.Date(2026, 5, 1, 0, 0, 0, 0, bjt),
			wantKey:  "2026-05",
		},
		{
			name:     "negative resetDay falls back to calendar month 1st",
			now:      time.Date(2026, 8, 12, 9, 0, 0, 0, bjt),
			resetDay: -5,
			wantTime: time.Date(2026, 8, 1, 0, 0, 0, 0, bjt),
			wantKey:  "2026-08",
		},
		{
			name:     "resetDay>28 falls back to calendar month 1st",
			now:      time.Date(2026, 8, 30, 9, 0, 0, 0, bjt),
			resetDay: 29,
			wantTime: time.Date(2026, 8, 1, 0, 0, 0, 0, bjt),
			wantKey:  "2026-08",
		},
		{
			name:     "day equal to resetDay starts current month",
			now:      time.Date(2026, 5, 15, 0, 0, 0, 0, bjt),
			resetDay: 15,
			wantTime: time.Date(2026, 5, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2026-05-15",
		},
		{
			name:     "day after resetDay starts current month",
			now:      time.Date(2026, 5, 22, 23, 59, 59, 0, bjt),
			resetDay: 15,
			wantTime: time.Date(2026, 5, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2026-05-15",
		},
		{
			name:     "day before resetDay starts previous month",
			now:      time.Date(2026, 5, 14, 23, 59, 59, 0, bjt),
			resetDay: 15,
			wantTime: time.Date(2026, 4, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2026-04-15",
		},
		{
			name:     "January before resetDay rolls back to previous year December",
			now:      time.Date(2026, 1, 10, 8, 0, 0, 0, bjt),
			resetDay: 15,
			wantTime: time.Date(2025, 12, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2025-12-15",
		},
		{
			name:     "March in non-leap year with resetDay=28 rolls back to Feb 28",
			now:      time.Date(2025, 3, 5, 12, 0, 0, 0, bjt),
			resetDay: 28,
			wantTime: time.Date(2025, 2, 28, 0, 0, 0, 0, bjt),
			wantKey:  "2025-02-28",
		},
		{
			name:     "Leap year Feb 29 with resetDay=28 stays in Feb 28",
			now:      time.Date(2024, 2, 29, 10, 0, 0, 0, bjt),
			resetDay: 28,
			wantTime: time.Date(2024, 2, 28, 0, 0, 0, 0, bjt),
			wantKey:  "2024-02-28",
		},
		{
			name:     "Leap year Feb 27 with resetDay=28 rolls back to Jan 28",
			now:      time.Date(2024, 2, 27, 23, 59, 0, 0, bjt),
			resetDay: 28,
			wantTime: time.Date(2024, 1, 28, 0, 0, 0, 0, bjt),
			wantKey:  "2024-01-28",
		},
		{
			name:     "Leap year March 1 with resetDay=28 rolls back to Feb 28",
			now:      time.Date(2024, 3, 1, 0, 0, 1, 0, bjt),
			resetDay: 28,
			wantTime: time.Date(2024, 2, 28, 0, 0, 0, 0, bjt),
			wantKey:  "2024-02-28",
		},
		{
			name:     "UTC timestamp after 16:00 crosses into next Beijing day",
			now:      time.Date(2026, 5, 14, 16, 0, 0, 0, time.UTC), // 2026-05-15 00:00:00 +08:00
			resetDay: 15,
			wantTime: time.Date(2026, 5, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2026-05-15",
		},
		{
			name:     "UTC timestamp before 16:00 stays on prior Beijing day",
			now:      time.Date(2026, 5, 14, 15, 59, 59, 0, time.UTC), // 2026-05-14 23:59:59 +08:00
			resetDay: 15,
			wantTime: time.Date(2026, 4, 15, 0, 0, 0, 0, bjt),
			wantKey:  "2026-04-15",
		},
		{
			name:     "UTC month-end crosses into next Beijing calendar month for resetDay=1",
			now:      time.Date(2026, 1, 31, 16, 0, 0, 0, time.UTC), // 2026-02-01 00:00:00 +08:00
			resetDay: 1,
			wantTime: time.Date(2026, 2, 1, 0, 0, 0, 0, bjt),
			wantKey:  "2026-02",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTime, gotKey := CycleStartForResetDay(tc.now, tc.resetDay)
			if gotKey != tc.wantKey {
				t.Fatalf("cycleKey=%q, want %q", gotKey, tc.wantKey)
			}
			if !gotTime.Equal(tc.wantTime) {
				t.Fatalf("cycleStart=%v, want %v", gotTime, tc.wantTime)
			}
			_, offset := gotTime.Zone()
			if offset != 8*3600 {
				t.Fatalf("expected Beijing UTC+8 zone offset, got %d", offset)
			}
		})
	}
}
