package main

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/valyala/fasthttp"
)

// The contemporary mainland China holiday schedule uses UTC+8 year boundaries.
var calendarZone = time.FixedZone("China Standard Time", 8*60*60)

var calendarText = strings.NewReplacer(
	"\r\n", "\\n", "\r", "\\n", "\n", "\\n",
	"\\", "\\\\", ";", "\\;", ",", "\\,",
)

// writeCalendarLine folds physical lines at 75 octets without splitting UTF-8.
func writeCalendarLine(dst *strings.Builder, line string) {
	width := 0
	for _, r := range line {
		size := utf8.RuneLen(r)
		if width+size > 75 {
			dst.WriteString("\r\n ")
			width = 1
		}
		dst.WriteRune(r)
		width += size
	}
	dst.WriteString("\r\n")
}

func renderHolidayCalendar(schedule map[string]Holiday, now time.Time) string {
	year := now.In(calendarZone).Year()
	var dates []time.Time
	for date, entry := range schedule {
		// Use the official schedule, not isHoliday's weekend/weekday fallback.
		if entry.Type != "假日" && entry.Type != "补班日" {
			continue
		}
		day, err := time.Parse(time.DateOnly, date)
		if err == nil && day.Year() >= year-1 && day.Year() <= year+1 {
			dates = append(dates, day)
		}
	}
	if len(dates) == 0 {
		return ""
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })

	var calendar strings.Builder
	for _, line := range []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Dreace//ChinaHolidayAPI//ZH-CN",
		"CALSCALE:GREGORIAN",
		"X-WR-CALNAME:中国大陆节假日与补班",
	} {
		writeCalendarLine(&calendar, line)
	}
	stamp := now.UTC().Format("20060102T150405Z")
	for _, day := range dates {
		entry := schedule[day.Format(time.DateOnly)]
		start := day.Format("20060102")
		summary := entry.Note
		if summary == "" {
			summary = entry.Type
		}
		if entry.Type == "补班日" && !strings.Contains(summary, "补班") {
			summary = "补班：" + summary
		}
		for _, line := range []string{
			"BEGIN:VEVENT",
			"UID:" + start + "@holiday.dreace.top",
			"DTSTAMP:" + stamp,
			"DTSTART;VALUE=DATE:" + start,
			"DTEND;VALUE=DATE:" + day.AddDate(0, 0, 1).Format("20060102"),
			"SUMMARY:" + calendarText.Replace(summary),
			"CATEGORIES:" + entry.Type,
			"TRANSP:TRANSPARENT",
			"END:VEVENT",
		} {
			writeCalendarLine(&calendar, line)
		}
	}
	writeCalendarLine(&calendar, "END:VCALENDAR")
	return calendar.String()
}

func holidayCalendarHandler(ctx *fasthttp.RequestCtx, now time.Time) {
	if !ctx.IsGet() && !ctx.IsHead() {
		ctx.Response.Header.Set("Allow", "GET, HEAD")
		ctx.Error("Method Not Allowed", fasthttp.StatusMethodNotAllowed)
		return
	}
	calendar := renderHolidayCalendar(holidays, now)
	if calendar == "" {
		ctx.Error("No published holiday data for this period", fasthttp.StatusNotFound)
		return
	}
	ctx.SetContentType("text/calendar; charset=utf-8")
	ctx.Response.Header.Set("Content-Disposition", "inline; filename=holidays.ics")
	ctx.SetBodyString(calendar)
}
