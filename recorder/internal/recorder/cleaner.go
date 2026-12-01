package recorder

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wrir-recorder/internal/storage"
)

type Cleaner struct {
	dataDir     string
	archiveDir  string
	archiveDays int
	store       *storage.FS
}

func NewCleaner(dataDir string, archiveDays int, store *storage.FS) *Cleaner {
	return &Cleaner{
		dataDir:     dataDir,
		archiveDir:  filepath.Join(dataDir, "archive"),
		archiveDays: archiveDays,
		store:       store,
	}
}

func (c *Cleaner) Tick(now time.Time) {
	// 1. Retire published shows older than 90 days → archive
	archiveCutoff := now.AddDate(0, 0, -c.archiveDays)
	_ = filepath.Walk(filepath.Join(c.dataDir, "publish"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if info.ModTime().Before(archiveCutoff) {
			if err := c.retire(path); err != nil {
				fmt.Printf("[cleaner] retire failed %s: %v\n", path, err)
			}
		}
		return nil
	})

	// 2. Delete orphaned partial recordings older than 7 days
	partialCutoff := now.AddDate(0, 0, -7)
	_ = filepath.Walk(filepath.Join(c.dataDir, "recording"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".mp3") {
			return nil
		}
		if info.ModTime().Before(partialCutoff) {
			_ = os.Remove(path)
		}
		return nil
	})

	// Rebuild in-memory index from publish/ only
	c.store.RescanPublish()
}

// retire moves a .mp3 and its .json sidecar from publish/ to archive/
// while preserving the YYYY/MM/DD directory structure.
func (c *Cleaner) retire(filePath string) error {
	rel, err := filepath.Rel(filepath.Join(c.dataDir, "publish"), filePath)
	if err != nil {
		return err
	}

	dstDir := filepath.Join(c.archiveDir, filepath.Dir(rel))
	_ = os.MkdirAll(dstDir, 0755)

	dst := filepath.Join(dstDir, filepath.Base(rel))
	if err := os.Rename(filePath, dst); err != nil {
		return err
	}

	// Move JSON sidecar if it exists
	sidecar := filePath[:len(filePath)-4] + ".json"
	if _, err := os.Stat(sidecar); err == nil {
		sidecarDst := dst[:len(dst)-4] + ".json"
		_ = os.Rename(sidecar, sidecarDst)
	}

	// Clean up empty year/month/day directories
	c.pruneEmptyDirs(filepath.Dir(filePath))

	fmt.Printf("[cleaner] retired %s\n", rel)
	return nil
}

func (c *Cleaner) pruneEmptyDirs(start string) {
	dir := start
	publishRoot := filepath.Join(c.dataDir, "publish")
	for {
		if dir == publishRoot {
			break
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			break
		}
		os.Remove(dir)
		dir = filepath.Dir(dir)
	}
}
