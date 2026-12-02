package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dhowden/tag"
)

func (fs *FS) RescanLive() error {
	liveDir := filepath.Join(fs.dataDir, "live")
	fmt.Printf("[live-scan] scanning %s\n", liveDir)

	var updated []LiveTrack

	err := filepath.Walk(liveDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".mp3" && ext != ".ogg" && ext != ".flac" && ext != ".wav" {
			return nil
		}

		// Try sidecar first
		side := path + ".json"
		if b, err := os.ReadFile(side); err == nil {
			var stub LiveTrack
			if err := json.Unmarshal(b, &stub); err == nil {
				stub.FilePath = path
				stub.FileSize = info.Size()
				updated = append(updated, stub)
				return nil
			}
		}

		rel, _ := filepath.Rel(liveDir, path)
		rel = strings.TrimSuffix(rel, ext)
		parts := strings.Split(rel, string(filepath.Separator))

		var artist, show, title, trackNo string

		// Try ID3 first
		if f, err := os.Open(path); err == nil {
			if m, err := tag.ReadFrom(f); err == nil {
				f.Close()
				artist = m.Artist()
				title = m.Title()
				album := m.Album()
				track, _ := m.Track()

				// dhowden/tag returns "" for missing fields, so fall back to path logic
				if artist == "" {
					artist = "Unknown"
				}
				if title == "" {
					title = filepath.Base(strings.TrimSuffix(rel, ext))
				}
				if album != "" {
					show = album
				}

				updated = append(updated, LiveTrack{
					ID:       slugify(artist + "-" + title),
					Artist:   artist,
					Title:    title,
					Show:     show,
					Date:     time.Now().Format("2006-01-02"),
					Genre:    "Live",
					FilePath: path,
					FileSize: info.Size(),
					TrackNo:  strconv.Itoa(track),
				})
				return nil
			}
			f.Close()
		}

		switch len(parts) {
		case 0:
			return nil
		case 1:
			// Flat file: try "Artist - Title" or "## Title" parsing
			title = parts[0]
			if idx := strings.Index(title, " - "); idx > 0 {
				artist = strings.TrimSpace(title[:idx])
				title = strings.TrimSpace(title[idx+3:])
			} else {
				artist = "Unknown"
			}
			show = ""
		default:
			// Directory tree: Artist/Show/.../Track
			artist = parts[0]
			show = filepath.Join(parts[1 : len(parts)-1]...)
			title = parts[len(parts)-1]
		}

		// If title looks like "12 If You Intend", pull out leading track number
		if i := strings.IndexFunc(title, func(r rune) bool { return !unicode.IsDigit(r) && !unicode.IsSpace(r) }); i > 0 {
			prefix := strings.TrimSpace(title[:i])
			if _, err := strconv.Atoi(prefix); err == nil {
				trackNo = prefix
				title = strings.TrimSpace(title[i:])
			}
		}

		updated = append(updated, LiveTrack{
			ID:       slugify(artist + "-" + title),
			Artist:   artist,
			Title:    title,
			Show:     show,
			TrackNo:  trackNo,
			Date:     time.Now().Format("2006-01-02"),
			Genre:    "Live",
			FilePath: path,
			FileSize: info.Size(),
		})

		return nil
	})

	if err != nil {
		fmt.Printf("[live-scan] walk error: %v\n", err)
	}

	sort.Slice(updated, func(i, j int) bool { return updated[i].FilePath < updated[j].FilePath })

	fs.mu.Lock()
	fs.live = updated
	fs.mu.Unlock()

	fmt.Printf("[live-scan] indexed %d tracks\n", len(updated))

	b, _ := json.MarshalIndent(updated, "", "  ")
	return os.WriteFile(filepath.Join(fs.dataDir, "live.json"), b, 0644)
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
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
