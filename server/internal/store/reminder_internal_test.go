package store

import (
	"testing"
	"time"
)

// 还款日落在当月的判断：未到就本月，已过就下月；31 日要夹到当月最后一天。
func TestNextDueDate(t *testing.T) {
	loc := time.Local
	cases := []struct {
		today  time.Time
		dueDay int
		expect string
	}{
		{time.Date(2026, 12, 10, 9, 0, 0, 0, loc), 15, "2026-12-15"},
		{time.Date(2026, 12, 20, 9, 0, 0, 0, loc), 15, "2027-01-15"},
		{time.Date(2026, 12, 10, 9, 0, 0, 0, loc), 10, "2026-12-10"}, // 当天也算
		{time.Date(2026, 2, 5, 9, 0, 0, 0, loc), 31, "2026-02-28"},   // 二月夹到 28 日
		{time.Date(2026, 1, 31, 9, 0, 0, 0, loc), 31, "2026-01-31"},
	}
	for _, c := range cases {
		got := nextDueDate(c.today, c.dueDay)
		if got.Format("2006-01-02") != c.expect {
			t.Errorf("today=%s dueDay=%d → %s，期望 %s",
				c.today.Format("2006-01-02"), c.dueDay, got.Format("2006-01-02"), c.expect)
		}
	}
}
