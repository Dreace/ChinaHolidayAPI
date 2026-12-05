package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type Holiday struct {
	Type string `json:"type"`
	Note string `json:"note"`
}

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
	for i := 0; i < len(dates); {
		day := dates[i]
		entry := schedule[day.Format(time.DateOnly)]
		// DTEND is exclusive. Extend the event only over adjacent dates
		// with the same holiday name and type.
		end := day.AddDate(0, 0, 1)
		i++
		for i < len(dates) && dates[i].Equal(end) && schedule[dates[i].Format(time.DateOnly)] == entry {
			end = end.AddDate(0, 0, 1)
			i++
		}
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
			"DTEND;VALUE=DATE:" + end.Format("20060102"),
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

func loadSchedule(dataDir string) (map[string]Holiday, error) {
	files, err := filepath.Glob(filepath.Join(dataDir, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no holiday JSON files found in %s", dataDir)
	}
	schedule := make(map[string]Holiday)
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var entries map[string]Holiday
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for date, entry := range entries {
			schedule[date] = entry
		}
	}
	return schedule, nil
}

func generateSnapshot(dataDir, outputPath string, now time.Time) error {
	schedule, err := loadSchedule(dataDir)
	if err != nil {
		return err
	}
	calendar := renderHolidayCalendar(schedule, now)
	if calendar == "" {
		return fmt.Errorf("no published holiday data for the three-year window")
	}
	return os.WriteFile(outputPath, []byte(calendar), 0644)
}

func main() {
	if err := generateSnapshot("holidays", "holidays.ics", time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
