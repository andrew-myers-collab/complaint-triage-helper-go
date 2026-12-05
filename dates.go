package main

// Calendar dates and the reference dates from the awareness date.
// There is no holiday calendar.

import (
	"regexp"
	"strconv"
	"time"
)

const refLabel = "Reference dates only. The reviewer decides which time frame, if any, applies " +
	"(see 21 CFR 803.50 and 803.53)."

const isoDay = "2006-01-02"

// The ISO 8601 calendar date forms that the original accepts:
// YYYY-MM-DD, YYYYMMDD, YYYY-Www, YYYYWww, YYYY-Www-D, and YYYYWwwD.
var (
	calendarForm = regexp.MustCompile(`^(\d{4})-?(\d{2})-?(\d{2})$`)
	weekForms    = []*regexp.Regexp{
		regexp.MustCompile(`^(\d{4})-W(\d{2})(?:-(\d))?$`),
		regexp.MustCompile(`^(\d{4})W(\d{2})(\d)?$`),
	}
)

// parseDay reads an ISO 8601 date and rejects a day that does not exist.
func parseDay(s string) (time.Time, bool) {
	if m := calendarForm.FindStringSubmatch(s); m != nil && (len(s) == 8 || len(s) == 10) {
		y, mo, d := atoi(m[1]), atoi(m[2]), atoi(m[3])
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
		if y < 1 || t.Year() != y || int(t.Month()) != mo || t.Day() != d {
			return time.Time{}, false
		}
		return t, true
	}
	var m []string
	for _, re := range weekForms {
		if m == nil {
			m = re.FindStringSubmatch(s)
		}
	}
	if m == nil {
		return time.Time{}, false
	}
	y, w, d := atoi(m[1]), atoi(m[2]), 1
	if m[3] != "" {
		d = atoi(m[3])
	}
	_, lastWeek := time.Date(y, 12, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
	if y < 1 || w < 1 || w > lastWeek || d < 1 || d > 7 {
		return time.Time{}, false
	}
	jan4 := time.Date(y, 1, 4, 0, 0, 0, 0, time.UTC)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, (w-1)*7+d-1), true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// plusWorkDays adds count work days (Monday to Friday) to day.
func plusWorkDays(day time.Time, count int) time.Time {
	for count > 0 {
		day = day.AddDate(0, 0, 1)
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			count--
		}
	}
	return day
}

// referenceDates returns the reference dates for an awareness date.
func referenceDates(aware time.Time) *Object {
	return obj(
		"aware", aware.Format(isoDay),
		"plus_30_calendar_days", aware.AddDate(0, 0, 30).Format(isoDay),
		"plus_5_work_days", plusWorkDays(aware, 5).Format(isoDay),
	)
}
