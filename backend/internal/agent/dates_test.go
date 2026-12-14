package agent

import (
	"testing"
	"time"
)

func TestQuestionDates(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct{ question, key, start, end string }{
		{"比较上月和本月", "上月", "2025-12-01", "2025-12-31"},
		{"去年到现在的销售额", "去年到现在", "2025-01-01", "2026-01-15"},
		{"2024年2月", "2024年2月", "2024-02-01", "2024-02-29"},
		{"法国 2011 年 11 月与 10 月销量", "2011年10月", "2011-10-01", "2011-10-31"},
		{"2011年11月至2012年3月", "2012年3月", "2012-03-01", "2012-03-31"},
		{"上周", "上周", "2026-01-05", "2026-01-11"},
		{"近 7 天", "近 7 天", "2026-01-09", "2026-01-15"},
		{"2011年第四季度", "2011年第四季度", "2011-10-01", "2011-12-31"},
	}
	for _, c := range cases {
		got := questionDates(c.question, now)[c.key]
		if got.From != c.start || got.To != c.end {
			t.Errorf("%s %v", c.question, got)
		}
	}
	if len(questionDates("全部历史", now)) != 0 {
		t.Fatal("全部历史不限定日期")
	}
}
