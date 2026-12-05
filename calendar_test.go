package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/valyala/fasthttp"
)

func TestHolidayCalendarRangeAndEvents(t *testing.T) {
	schedule := map[string]Holiday{
		"2024-12-31": {Type: "假日", Note: "过早"},
		"2025-01-01": {Type: "假日", Note: "元旦"},
		"2026-01-03": {Type: "假日", Note: "元旦"},
		"2026-01-04": {Type: "补班日", Note: "元旦补班"},
		"2026-01-06": {Type: "工作日", Note: "普通工作日"},
		"2027-12-31": {Type: "假日", Note: "年末"},
		"2028-01-01": {Type: "假日", Note: "下一窗口"},
		"2026-02-30": {Type: "假日", Note: "无效日期"},
	}
	// It is already Jan 1 in Beijing, but still Dec 31 in UTC.
	now := time.Date(2025, 12, 31, 16, 0, 0, 0, time.UTC)
	body := renderHolidayCalendar(schedule, now)
	for _, want := range []string{
		"DTSTAMP:20251231T160000Z",
		"DTSTART;VALUE=DATE:20250101",
		"DTSTART;VALUE=DATE:20260103",
		"DTSTART;VALUE=DATE:20260104",
		"DTSTART;VALUE=DATE:20271231",
		"DTEND;VALUE=DATE:20280101",
		"SUMMARY:元旦补班",
		"CATEGORIES:补班日",
	} {
		if !strings.Contains(body, want+"\r\n") {
			t.Errorf("missing %q", want)
		}
	}
	if got := strings.Count(body, "BEGIN:VEVENT\r\n"); got != 4 {
		t.Fatalf("got %d events, want 4", got)
	}
	for _, date := range []string{"20241231", "20260105", "20260106", "20260230", "20280101"} {
		if strings.Contains(body, "DTSTART;VALUE=DATE:"+date+"\r\n") {
			t.Errorf("unexpected event on %s", date)
		}
	}
	before := renderHolidayCalendar(schedule, now.Add(-time.Second))
	if !strings.Contains(before, "UID:20241231@holiday.dreace.top\r\n") ||
		strings.Contains(before, "UID:20271231@holiday.dreace.top\r\n") {
		t.Fatal("window rolled before midnight in Beijing")
	}
	uid := "UID:20250101@holiday.dreace.top\r\n"
	if !strings.Contains(before, uid) || !strings.Contains(body, uid) {
		t.Fatal("event UID changed at rollover")
	}
}

func TestCalendarTextEscapingAndFolding(t *testing.T) {
	label := strings.Repeat("节", 30) + ",;\\\r\n次日"
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	body := renderHolidayCalendar(map[string]Holiday{
		"2026-01-01": {Type: "假日", Note: label},
	}, now)
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) || strings.ContainsAny(line, "\r\n") {
			t.Errorf("invalid physical line %q", line)
		}
	}
	unfolded := strings.ReplaceAll(body, "\r\n ", "")
	want := "SUMMARY:" + strings.Repeat("节", 30) + "\\,\\;\\\\\\n次日\r\n"
	if !strings.Contains(unfolded, want) {
		t.Errorf("missing escaped, unfolded summary %q", want)
	}
}

func TestHolidayCalendarRoute(t *testing.T) {
	original := holidays
	t.Cleanup(func() { holidays = original })
	date := time.Now().In(calendarZone).Format(time.DateOnly)
	holidays = map[string]Holiday{date: {Type: "假日", Note: "测试假期"}}

	var ctx fasthttp.RequestCtx
	ctx.Request.SetRequestURI("/holidays.ics")
	ctx.Request.Header.SetMethod(fasthttp.MethodGet)
	requestHandler(&ctx)
	if ctx.Response.StatusCode() != fasthttp.StatusOK ||
		string(ctx.Response.Header.ContentType()) != "text/calendar; charset=utf-8" ||
		!strings.HasPrefix(string(ctx.Response.Body()), "BEGIN:VCALENDAR\r\n") {
		t.Fatalf("unexpected calendar response: %s", &ctx.Response)
	}

	var post fasthttp.RequestCtx
	post.Request.SetRequestURI("/holidays.ics")
	post.Request.Header.SetMethod(fasthttp.MethodPost)
	requestHandler(&post)
	if post.Response.StatusCode() != fasthttp.StatusMethodNotAllowed {
		t.Errorf("POST response: %d", post.Response.StatusCode())
	}

	var absent fasthttp.RequestCtx
	absent.Request.Header.SetMethod(fasthttp.MethodGet)
	holidayCalendarHandler(&absent, time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	if absent.Response.StatusCode() != fasthttp.StatusNotFound {
		t.Errorf("no-data response: %d", absent.Response.StatusCode())
	}
}

func TestCheckedInCalendarMatchesEmbeddedSchedule(t *testing.T) {
	got, err := os.ReadFile("holidays.ics")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(got), "\r\nDTSTAMP:")
	stamp, _, _ := strings.Cut(after, "\r\n")
	asOf, err := time.Parse("20060102T150405Z", stamp)
	if !found || err != nil {
		t.Fatalf("snapshot has invalid DTSTAMP: %q", stamp)
	}
	schedule := make(map[string]Holiday)
	files, err := holidayFiles.ReadDir("holidays")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		data, err := holidayFiles.ReadFile("holidays/" + file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &schedule); err != nil {
			t.Fatal(err)
		}
	}
	if want := renderHolidayCalendar(schedule, asOf); string(got) != want {
		t.Fatal("holidays.ics does not match the schedule; regenerate it from /holidays.ics")
	}
}
