package schedule

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const weekMinutes = 7 * 24 * 60

var dayOrder = map[string]int{
	"Sunday": 0, "Monday": 1, "Tuesday": 2, "Wednesday": 3,
	"Thursday": 4, "Friday": 5, "Saturday": 6,
}

type Slot struct {
	DayOfWeek       string `json:"day_of_week"`
	StartTime       string `json:"start_time"` // HHMM
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	Category        string `json:"category"`
	Host            string `json:"host"`
	URL             string `json:"url"`
	ImageURL        string `json:"image_url"`
	DurationMinutes int    `json:"duration_minutes"`
}

func (s Slot) weekMinute() int {
	d := dayOrder[s.DayOfWeek]
	h, _ := strconv.Atoi(s.StartTime[:2])
	m, _ := strconv.Atoi(s.StartTime[2:])
	return d*24*60 + h*60 + m
}

func FetchAndParse(url, stalePath string) ([]Slot, error) {
	body, err := fetch(url, stalePath)
	if err != nil {
		return nil, err
	}
	raw := parseCSV(body)
	return calculateDurations(raw), nil
}

func fetch(url, stalePath string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return readStale(stalePath, err)
	}
	req.Header.Set("User-Agent", "WRIR-Recorder/1.0")
	client := &http.Client{Timeout: 30 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return readStale(stalePath, err)
	}
	defer resp.Body.Close()

	// Read body regardless of status (Cloudflare sends HTML on 403)
	const maxBody = 512 * 1024
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	html := strings.Contains(string(body), "<!DOCTYPE") || strings.Contains(string(body), "<html")

	// If we got a good response with real CSV, cache it and return
	if resp.StatusCode == 200 && !html {
		_ = os.WriteFile(stalePath, body, 0644)
		return string(body), nil
	}

	// If we got a challenge page (200 or 403 with HTML), treat as fetch failure
	if html {
		return readStale(stalePath, fmt.Errorf("cloudflare challenge (status %d)", resp.StatusCode))
	}

	// Any other non-200 (502, 504, etc.)
	return readStale(stalePath, fmt.Errorf("HTTP %d", resp.StatusCode))
}

func readStale(stalePath string, fetchErr error) (string, error) {
	b, err := os.ReadFile(stalePath)
	if err != nil {
		return "", fmt.Errorf("fetch failed (%v) and no stale schedule available", fetchErr)
	}
	return string(b), nil
}

func parseCSV(text string) []Slot {
	var slots []Slot
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 8 {
			continue
		}
		slots = append(slots, Slot{
			DayOfWeek: strings.TrimSpace(parts[0]),
			StartTime: strings.TrimSpace(parts[1]),
			Slug:      strings.TrimSpace(parts[2]),
			Title:     strings.Trim(strings.TrimSpace(parts[3]), `"`),
			Category:  strings.TrimSpace(parts[4]),
			Host:      strings.TrimSpace(parts[5]),
			URL:       strings.TrimSpace(parts[6]),
			ImageURL:  strings.TrimSpace(parts[7]),
		})
	}
	return slots
}

func calculateDurations(raw []Slot) []Slot {
	type item struct {
		slot Slot
		mins int
	}
	items := make([]item, len(raw))
	for i, s := range raw {
		items[i] = item{slot: s, mins: s.weekMinute()}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mins < items[j].mins })

	// Deduplicate exact day+time collisions so duration math is stable
	// Duplicates are dropped from the record planner. Log if necessary.
	seen := map[string]bool{}
	dedup := make([]item, 0, len(items))
	for _, it := range items {
		key := it.slot.DayOfWeek + "|" + it.slot.StartTime
		if seen[key] {
			continue
		}
		seen[key] = true
		dedup = append(dedup, it)
	}

	out := make([]Slot, len(dedup))
	for i, it := range dedup {
		var dur int
		if i+1 < len(dedup) {
			dur = dedup[i+1].mins - it.mins
		} else {
			dur = (dedup[0].mins + weekMinutes) - it.mins
		}
		it.slot.DurationMinutes = dur
		out[i] = it.slot
	}
	return out
}

// ExpectedForDay returns all shows that should air on the given local day.
func ExpectedForDay(slots []Slot, day time.Time) []ExpectedShow {
	loc := day.Location()
	base := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	wd := day.Weekday().String()

	var out []ExpectedShow
	for _, s := range slots {
		if s.DayOfWeek != wd {
			continue
		}
		h, _ := strconv.Atoi(s.StartTime[:2])
		m, _ := strconv.Atoi(s.StartTime[2:])
		start := base.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
		end := start.Add(time.Duration(s.DurationMinutes) * time.Minute)

		out = append(out, ExpectedShow{
			Datestamp: start.Format("200601021504"),
			Slot:      s,
			Start:     start,
			End:       end,
		})
	}
	return out
}

type ExpectedShow struct {
	Datestamp string
	Slot      Slot
	Start     time.Time
	End       time.Time
}

// SlotAt returns the schedule slot active at time t (handles wrap-around).
func SlotAt(slots []Slot, t time.Time) *Slot {
	tm := weekMinuteOfTime(t)
	for i := range slots {
		sm := slots[i].weekMinute()
		em := sm + slots[i].DurationMinutes
		if em <= weekMinutes {
			if tm >= sm && tm < em {
				return &slots[i]
			}
		} else {
			if tm >= sm || tm < (em-weekMinutes) {
				return &slots[i]
			}
		}
	}
	return nil
}

func weekMinuteOfTime(t time.Time) int {
	d := int(t.Weekday())
	return d*24*60 + t.Hour()*60 + t.Minute()
}

func FetchRaw(url, stalePath string) (string, error) {
	return fetch(url, stalePath)
}

func ParseCSV(text string) []Slot {
	return parseCSV(text)
}

func CalculateDurations(raw []Slot) []Slot {
	return calculateDurations(raw)
}

func NextExpected(slots []Slot, now time.Time) *ExpectedShow {
	loc := now.Location()
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	var candidates []ExpectedShow
	for offset := 0; offset < 3; offset++ {
		day := base.AddDate(0, 0, offset)
		candidates = append(candidates, ExpectedForDay(slots, day)...)
	}

	var next *ExpectedShow
	for i := range candidates {
		if candidates[i].Start.After(now) {
			if next == nil || candidates[i].Start.Before(next.Start) {
				n := candidates[i]
				next = &n
			}
		}
	}
	return next
}
