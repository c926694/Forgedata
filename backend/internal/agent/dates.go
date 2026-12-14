package agent

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type dateRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

var calendarMonth = regexp.MustCompile(`([0-9]{4})\s*年\s*(0?[1-9]|1[0-2])\s*月((?:\s*(?:以及|和|与|及|跟|、)\s*(?:0?[1-9]|1[0-2])\s*月)*)`)
var monthNumber = regexp.MustCompile(`([0-9]{1,2})\s*月`)
var recentDays = regexp.MustCompile(`(?:最近|过去|近)\s*([1-9][0-9]{0,4})\s*天`)
var quarterNumber = regexp.MustCompile(`([0-9]{4})\s*年\s*第?([1-4一二三四])\s*季度`)

func period(start time.Time, months int) dateRange {
	return dateRange{start.Format(time.DateOnly), start.AddDate(0, months, -1).Format(time.DateOnly)}
}

// 只展开问题里出现的日期。并列月份共享年份，跨年范围保留各自年份。
func questionDates(question string, now time.Time) map[string]dateRange {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	first := time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
	ranges := map[string]dateRange{}
	for term, offset := range map[string]int{"上个月": -1, "上月": -1, "本月": 0, "这个月": 0, "下月": 1} {
		if strings.Contains(question, term) {
			ranges[term] = period(first.AddDate(0, offset, 0), 1)
		}
	}
	for term, offset := range map[string]int{"上周": -1, "本周": 0, "这周": 0, "下周": 1} {
		if strings.Contains(question, term) {
			start := today.AddDate(0, 0, 7*offset-(int(today.Weekday())+6)%7)
			ranges[term] = dateRange{start.Format(time.DateOnly), start.AddDate(0, 0, 6).Format(time.DateOnly)}
		}
	}
	for term, offset := range map[string]int{"去年": -1, "今年": 0, "前年": -2} {
		if strings.Contains(question, term) {
			span := period(time.Date(y+offset, 1, 1, 0, 0, 0, 0, now.Location()), 12)
			for _, end := range []string{"至今", "到现在", "到今天"} {
				if strings.Contains(question, term+end) {
					span.To = today.Format(time.DateOnly)
					term += end
					break
				}
			}
			ranges[term] = span
		}
	}
	for _, match := range recentDays.FindAllStringSubmatch(question, -1) {
		days, _ := strconv.Atoi(match[1])
		if days <= 36600 {
			ranges[match[0]] = dateRange{today.AddDate(0, 0, 1-days).Format(time.DateOnly), today.Format(time.DateOnly)}
		}
	}
	for _, match := range calendarMonth.FindAllStringSubmatch(question, -1) {
		year, _ := strconv.Atoi(match[1])
		for _, part := range monthNumber.FindAllStringSubmatch(match[0], -1) {
			month, _ := strconv.Atoi(part[1])
			ranges[match[1]+"年"+part[1]+"月"] = period(time.Date(year, time.Month(month), 1, 0, 0, 0, 0, now.Location()), 1)
		}
	}
	for _, match := range quarterNumber.FindAllStringSubmatch(question, -1) {
		year, _ := strconv.Atoi(match[1])
		quarter := map[string]int{"1": 1, "一": 1, "2": 2, "二": 2, "3": 3, "三": 3, "4": 4, "四": 4}[match[2]]
		ranges[match[0]] = period(time.Date(year, time.Month(quarter*3-2), 1, 0, 0, 0, 0, now.Location()), 3)
	}
	return ranges
}
