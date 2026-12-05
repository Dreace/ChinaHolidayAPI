package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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

func TestHolidayCalendarMergesOnlyAdjacentMatchingDates(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	schedule := map[string]Holiday{
		"2026-12-31": {Type: "假日", Note: "元旦"},
		"2027-01-01": {Type: "假日", Note: "元旦"},
		"2027-02-05": {Type: "假日", Note: "春节"},
		"2027-02-06": {Type: "假日", Note: "春节"},
		"2027-02-07": {Type: "假日", Note: "另一假日"},
		"2027-02-08": {Type: "假日", Note: "春节"},
		"2027-02-09": {Type: "补班日", Note: "春节"},
		"2027-02-10": {Type: "补班日", Note: "春节"},
		"2027-02-12": {Type: "补班日", Note: "春节"},
	}
	body := renderHolidayCalendar(schedule, now)
	want := []struct{ start, end, category string }{
		{"20261231", "20270102", "假日"},
		{"20270205", "20270207", "假日"},
		{"20270207", "20270208", "假日"},
		{"20270208", "20270209", "假日"},
		{"20270209", "20270211", "补班日"},
		{"20270212", "20270213", "补班日"},
	}
	events := strings.Split(body, "BEGIN:VEVENT\r\n")[1:]
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d", len(events), len(want))
	}
	for i, event := range events {
		for _, line := range []string{
			"UID:" + want[i].start + "@holiday.dreace.top",
			"DTSTART;VALUE=DATE:" + want[i].start,
			"DTEND;VALUE=DATE:" + want[i].end,
			"CATEGORIES:" + want[i].category,
		} {
			if !strings.Contains(event, line+"\r\n") {
				t.Errorf("event %d missing %q", i, line)
			}
		}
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

func TestCheckedInCalendarMatchesGenerator(t *testing.T) {
	got, err := os.ReadFile("../../holidays.ics")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(got), "\r\nDTSTAMP:")
	stamp, _, _ := strings.Cut(after, "\r\n")
	asOf, err := time.Parse("20060102T150405Z", stamp)
	if !found || err != nil {
		t.Fatalf("snapshot has invalid DTSTAMP: %q", stamp)
	}
	path := filepath.Join(t.TempDir(), "holidays.ics")
	if err := generateSnapshot("../../holidays", path, asOf); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("holidays.ics does not match the schedule; regenerate with go run ./cmd/holiday-ics")
	}
}

func TestGenerateSnapshotWithoutDataKeepsExistingFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "2026.json"), []byte("{\"2026-01-01\":{\"type\":\"假日\",\"note\":\"元旦\"}}"), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "holidays.ics")
	if err := os.WriteFile(output, []byte("old snapshot"), 0644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := generateSnapshot(dir, output, now); err == nil {
		t.Fatal("expected error for an empty calendar")
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "old snapshot" {
		t.Fatalf("existing snapshot was changed: %q, %v", data, err)
	}
}
