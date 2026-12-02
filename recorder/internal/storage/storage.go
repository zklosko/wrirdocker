package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ShowMeta struct {
	Datestamp string    `json:"datestamp"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Presenter string    `json:"presenter"`
	Category  string    `json:"category"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	FilePath  string    `json:"-"`
	FileSize  int64     `json:"file_size"`
	URL       string    `json:"url"`
	ImageURL  string    `json:"image_url"`
	ShowURL   string    `json:"showurl"`
}

type LiveTrack struct {
	ID       string `json:"id"`
	Artist   string `json:"artist"`
	Title    string `json:"title"`
	Show     string `json:"show"`
	Date     string `json:"date"`
	Genre    string `json:"genre"`
	FilePath string `json:"-"`
	FileSize int64  `json:"file_size"`
	TrackNo  string `json:"trackNum,omitempty"`
}

type FS struct {
	dataDir string

	mu        sync.RWMutex
	shows     []ShowMeta
	live      []LiveTrack
	assembled map[string]bool
}

func NewFS(dataDir string) *FS {
	return &FS{
		dataDir:   dataDir,
		assembled: make(map[string]bool),
	}
}

func (fs *FS) Load() error {
	if b, err := os.ReadFile(filepath.Join(fs.dataDir, "assembled.json")); err == nil {
		_ = json.Unmarshal(b, &fs.assembled)
	}

	fs.RescanPublish()

	if b, err := os.ReadFile(filepath.Join(fs.dataDir, "live.json")); err == nil {
		_ = json.Unmarshal(b, &fs.live)
	}

	return nil
}

func (fs *FS) RescanPublish() {
	var shows []ShowMeta
	_ = filepath.Walk(filepath.Join(fs.dataDir, "publish"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".mp3") {
			return nil
		}
		base := strings.TrimSuffix(filepath.Base(path), ".mp3")
		parts := strings.SplitN(base, "-", 2)
		if len(parts) != 2 {
			return nil
		}
		ds, slug := parts[0], parts[1]

		meta := ShowMeta{Datestamp: ds, Slug: slug, FilePath: path, FileSize: info.Size()}
		if b, err := os.ReadFile(path[:len(path)-4] + ".json"); err == nil {
			_ = json.Unmarshal(b, &meta)
		}
		meta.Datestamp = ds
		meta.Slug = slug
		meta.FilePath = path
		meta.FileSize = info.Size()
		shows = append(shows, meta)
		return nil
	})

	sort.Slice(shows, func(i, j int) bool {
		return shows[i].Datestamp > shows[j].Datestamp
	})

	fs.mu.Lock()
	fs.shows = shows
	fs.mu.Unlock()
}
