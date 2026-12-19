package app

import (
	"testing"
	"time"
)

func TestInKeepaliveWindowCrossMidnightAndMonthDayBoundaries(t *testing.T) {
	overnight := KeepaliveRule{
		Enabled:   true,
		StartTime: "22:00",
		EndTime:   "06:00",
		StartDay:  1,
		EndDay:    15,
	}

	cases := []struct {
		name string
		at   time.Time
		rule KeepaliveRule
		want bool
	}{
		{
			name: "start_day_post_midnight_belongs_to_prev_month_end_outside",
			at:   time.Date(2026, 6, 1, 2, 0, 0, 0, BeijingLocation),
			rule: overnight,
			want: false,
		},
		{
			name: "start_day_before_start_time",
			at:   time.Date(2026, 6, 1, 21, 59, 0, 0, BeijingLocation),
			rule: overnight,
			want: false,
		},
		{
			name: "start_day_at_start_time",
			at:   time.Date(2026, 6, 1, 22, 0, 0, 0, BeijingLocation),
			rule: overnight,
			want: true,
		},
		{
			name: "day_2_post_midnight_belongs_to_day_1_inside",
			at:   time.Date(2026, 6, 2, 5, 59, 0, 0, BeijingLocation),
			rule: overnight,
			want: true,
		},
		{
			name: "end_day_late_evening_inside",
			at:   time.Date(2026, 6, 15, 23, 30, 0, 0, BeijingLocation),
			rule: overnight,
			want: true,
		},
		{
			name: "day_after_end_day_pre_end_time_continues_overnight_shift",
			at:   time.Date(2026, 6, 16, 3, 0, 0, 0, BeijingLocation),
			rule: overnight,
			want: true,
		},
		{
			name: "day_after_end_day_in_utc_converts_to_beijing_correctly",
			at:   time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC), // 2026-06-16 04:00 +08:00
			rule: overnight,
			want: true,
		},
		{
			name: "day_after_end_day_at_end_time_exits",
			at:   time.Date(2026, 6, 16, 6, 0, 0, 0, BeijingLocation),
			rule: overnight,
			want: false,
		},
		{
			name: "day_after_end_day_evening_outside",
			at:   time.Date(2026, 6, 16, 22, 0, 0, 0, BeijingLocation),
			rule: overnight,
			want: false,
		},
		{
			name: "march_1_post_midnight_after_feb_28_clamped_end_day",
			at:   time.Date(2026, 3, 1, 3, 0, 0, 0, BeijingLocation),
			rule: KeepaliveRule{Enabled: true, StartTime: "22:00", EndTime: "06:00", StartDay: 28, EndDay: 31},
			want: true,
		},
		{
			name: "same_day_window_normal_inside",
			at:   time.Date(2026, 6, 10, 12, 0, 0, 0, BeijingLocation),
			rule: KeepaliveRule{Enabled: true, StartTime: "08:00", EndTime: "20:00", StartDay: 1, EndDay: 15},
			want: true,
		},
		{
			name: "same_day_window_outside_day",
			at:   time.Date(2026, 6, 16, 12, 0, 0, 0, BeijingLocation),
			rule: KeepaliveRule{Enabled: true, StartTime: "08:00", EndTime: "20:00", StartDay: 1, EndDay: 15},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InKeepaliveWindow(tc.at, tc.rule); got != tc.want {
				t.Fatalf("InKeepaliveWindow(%s, %+v) = %v, want %v", tc.at.Format(time.RFC3339), tc.rule, got, tc.want)
			}
		})
	}
}
