package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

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
