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

func (fs *FS) IsAssembled(ds string) bool {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	return fs.assembled[ds]
}

func (fs *FS) MarkAssembled(ds string) error {
	fs.mu.Lock()
	fs.assembled[ds] = true
	fs.mu.Unlock()

	b, err := json.Marshal(fs.assembled)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(fs.dataDir, "assembled.json"), b, 0644)
}

func (fs *FS) AddShow(meta ShowMeta) error {
	side := meta.FilePath[:len(meta.FilePath)-4] + ".json"
	b, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(side, b, 0644); err != nil {
		return err
	}
	fs.mu.Lock()
	fs.shows = append([]ShowMeta{meta}, fs.shows...)
	fs.mu.Unlock()
	return nil
}

func (fs *FS) ListShows(category string) []ShowMeta {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	if category == "" || category == "nil" {
		return append([]ShowMeta(nil), fs.shows...)
	}
	out := make([]ShowMeta, 0)
	for _, s := range fs.shows {
		if strings.EqualFold(s.Category, category) {
			out = append(out, s)
		}
	}
	return out
}

func (fs *FS) GetShow(datestamp string) *ShowMeta {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	for _, s := range fs.shows {
		if s.Datestamp == datestamp {
			cp := s
			return &cp
		}
	}
	return nil
}

func (fs *FS) LiveArtists() []string {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	m := map[string]bool{}
	for _, t := range fs.live {
		m[t.Artist] = true
	}
	out := make([]string, 0, len(m))
	for a := range m {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func (fs *FS) LiveGenres() []string {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	m := map[string]bool{}
	for _, t := range fs.live {
		for _, g := range strings.Split(t.Genre, ";") {
			g = strings.TrimSpace(g)
			if g != "" {
				m[g] = true
			}
		}
	}
	out := make([]string, 0, len(m))
	for g := range m {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

func (fs *FS) LiveTracks(artist, genre, show string) []LiveTrack {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	out := make([]LiveTrack, 0)
	for _, t := range fs.live {
		if artist != "" && t.Artist != artist {
			continue
		}
		if show != "" && t.Show != show {
			continue
		}
		if genre != "" {
			found := false
			for _, g := range strings.Split(t.Genre, ";") {
				if strings.TrimSpace(g) == genre {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func (fs *FS) GetLiveTrack(id string) *LiveTrack {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	for _, t := range fs.live {
		if t.ID == id {
			cp := t
			return &cp
		}
	}
	return nil
}

func (fs *FS) ImportLiveTracks(tracks []LiveTrack) error {
	fs.mu.Lock()
	fs.live = append(fs.live, tracks...)
	fs.mu.Unlock()
	b, _ := json.MarshalIndent(fs.live, "", "  ")
	return os.WriteFile(filepath.Join(fs.dataDir, "live.json"), b, 0644)
}

func (fs *FS) StatusSummary() map[string]any {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	return map[string]any{
		"publish_count": len(fs.shows),
		"live_count":    len(fs.live),
		"assembled":     len(fs.assembled),
	}
}

func (fs *FS) IsPublished(ds string) bool {
	return fs.IsAssembled(ds)
}

func (fs *FS) MarkPublished(ds string) error {
	return fs.MarkAssembled(ds) // reuses assembled.json as published log
}
