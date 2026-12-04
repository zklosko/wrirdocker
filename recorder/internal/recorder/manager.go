package recorder

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"wrir-recorder/internal/schedule"
	"wrir-recorder/internal/storage"
)

type Manager struct {
	dataDir      string
	streamURL    string
	scheduleURL  string
	scheduleFile string
	tz           string
	store        *storage.FS
	quiet        bool

	mu       sync.Mutex
	active   map[string]*activeRec // datestamp -> in-flight recording
	slots    []schedule.Slot
	slotTime time.Time
}

type activeRec struct {
	cmd *exec.Cmd
	ds  string
}

type StatusInfo struct {
	Now       time.Time
	Current   *schedule.ExpectedShow
	Next      *schedule.ExpectedShow
	Recording bool
}

func NewManager(dataDir, streamURL, scheduleURL, scheduleFile, tz string, store *storage.FS, quiet bool) *Manager {
	return &Manager{
		dataDir: dataDir, streamURL: streamURL,
		scheduleURL: scheduleURL, scheduleFile: scheduleFile,
		tz: tz, store: store, quiet: quiet,
		active: make(map[string]*activeRec),
	}
}

func (m *Manager) Start() {
	go m.loop()
}

func (m *Manager) Stop() {
	m.mu.Lock()
	for _, rec := range m.active {
		if rec.cmd != nil && rec.cmd.Process != nil {
			_ = rec.cmd.Process.Signal(os.Interrupt)
		}
	}
	m.mu.Unlock()
	// Give signals time to land before process exit
	time.Sleep(2 * time.Second)
}

func (m *Manager) loop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	m.tick()
	for range ticker.C {
		m.tick()
	}
}

func (m *Manager) tick() {
	loc, _ := time.LoadLocation(m.tz)
	now := time.Now().In(loc)

	slots, err := schedule.FetchAndParse(m.scheduleURL, m.scheduleFile)
	if err != nil {
		fmt.Printf("[manager] schedule unavailable: %v\n", err)
		return
	}

	exp := m.expectedNow(slots, now)
	if exp == nil {
		// Nothing on air; any active show will finish naturally via -t
		return
	}

	m.mu.Lock()
	_, exists := m.active[exp.Datestamp]
	m.mu.Unlock()

	if exists {
		// Already spawned; recordShow goroutine handles cleanup
		return
	}

	if m.store.IsPublished(exp.Datestamp) {
		return
	}

	remaining := exp.End.Sub(now)
	if remaining <= 0 {
		return
	}

	fmt.Printf("[manager] starting %s (%s remaining)\n", exp.Datestamp, remaining.Round(time.Second))
	go m.recordShow(*exp, remaining)
}

// expectedNow checks yesterday + today to handle midnight-crossing shows
func (m *Manager) expectedNow(slots []schedule.Slot, now time.Time) *schedule.ExpectedShow {
	loc := now.Location()
	yesterday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -1)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	for _, day := range []time.Time{yesterday, today} {
		for _, exp := range schedule.ExpectedForDay(slots, day) {
			if !now.Before(exp.Start) && now.Before(exp.End) {
				return &exp
			}
		}
	}
	return nil
}

func (m *Manager) recordShow(exp schedule.ExpectedShow, duration time.Duration) {
	ds := exp.Datestamp
	slug := sanitize(exp.Slot.Slug)

	recDir := filepath.Join(m.dataDir, "recording",
		exp.Start.Format("2006"), exp.Start.Format("01"), exp.Start.Format("02"))
	_ = os.MkdirAll(recDir, 0755)
	recPath := filepath.Join(recDir, fmt.Sprintf("%s-%s.mp3", ds, slug))

	absPath, _ := filepath.Abs(recPath)
	durSec := int(duration.Seconds() + 2)

	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-reconnect", "1",
		"-reconnect_streamed", "1",
		"-reconnect_delay_max", "30",
		"-vn",
		"-i", m.streamURL,
		"-c:a", "copy",
		"-t", fmt.Sprintf("%d", durSec),
		absPath,
	}

	if m.quiet {
		args = append([]string{"-nostats"}, args...) // prepend to suppress progress spam
	}

	loc, _ := time.LoadLocation(m.tz)
	for {
		cmd := exec.Command("ffmpeg", args...)
		if m.quiet {
			cmd.Stdout = io.Discard
			cmd.Stderr = io.Discard
		} else {
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
		}

		m.mu.Lock()
		m.active[ds] = &activeRec{cmd: cmd, ds: ds}
		m.mu.Unlock()

		err := cmd.Run()

		m.mu.Lock()
		delete(m.active, ds)
		m.mu.Unlock()

		if err == nil {
			break
		}

		now := time.Now().In(loc)
		remaining := exp.End.Sub(now)
		if remaining <= 10*time.Second {
			m.errf("[manager] giving up on %s, stream failed near end\n", ds)
			return
		}

		m.errf("[manager] stream dropped for %s, retrying in 5s (%s left)\n", ds, remaining.Round(time.Second))
		time.Sleep(5 * time.Second)

		durSec = int(remaining.Seconds() + 2)
		// Update -t value (second-to-last element)
		args[len(args)-2] = fmt.Sprintf("%d", durSec)
	}

	pubDir := filepath.Join(m.dataDir, "publish",
		exp.Start.Format("2006"), exp.Start.Format("01"), exp.Start.Format("02"))
	_ = os.MkdirAll(pubDir, 0755)
	pubPath := filepath.Join(pubDir, fmt.Sprintf("%s-%s.mp3", ds, slug))

	if err := os.Rename(absPath, pubPath); err != nil {
		m.errf("[manager] move failed for %s: %v\n", ds, err)
		return
	}

	meta := storage.ShowMeta{
		Datestamp: ds,
		Slug:      slug,
		Title:     exp.Slot.Title,
		Presenter: exp.Slot.Host,
		Category:  exp.Slot.Category,
		Start:     exp.Start,
		End:       exp.End,
		FilePath:  pubPath,
		URL:       exp.Slot.URL,
		ImageURL:  exp.Slot.ImageURL,
		ShowURL:   exp.Slot.URL,
	}
	if st, err := os.Stat(pubPath); err == nil {
		meta.FileSize = st.Size()
	}
	_ = m.store.AddShow(meta)
	_ = m.store.MarkPublished(ds)

	m.logf("[manager] finished %s -> %s\n", ds, pubPath)
}

func sanitize(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", "-"))
}

// Status returns a snapshot for the quiet-mode printer.
func (m *Manager) Status(now time.Time) StatusInfo {
	m.mu.Lock()
	slots := m.slots
	m.mu.Unlock()

	if len(slots) == 0 {
		var err error
		slots, err = schedule.FetchAndParse(m.scheduleURL, m.scheduleFile)
		if err != nil {
			return StatusInfo{Now: now}
		}
	}

	cur := m.expectedNow(slots, now)
	nxt := schedule.NextExpected(slots, now)

	info := StatusInfo{
		Now:     now,
		Current: cur,
		Next:    nxt,
	}
	if cur != nil {
		m.mu.Lock()
		_, info.Recording = m.active[cur.Datestamp]
		m.mu.Unlock()
	}
	return info
}
