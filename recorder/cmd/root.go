package cmd

import (
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

var cfg = struct {
	DataDir          string
	StreamURL        string
	ScheduleURL      string
	ScheduleFile     string
	Bind             string
	TZ               string
	ArchiveDays      int
	LiveScanInterval time.Duration
	Quiet            bool
	Verbose          bool
}{
	StreamURL:        "http://files.wrir.org:8000/wrir",
	ScheduleURL:      "https://www.wrir.org/generate-schedule-csv",
	Bind:             ":8080",
	TZ:               "America/New_York",
	ArchiveDays:      90,
	LiveScanInterval: time.Hour,
}

var rootCmd = &cobra.Command{
	Use:   "recorder",
	Short: "WRIR stream recorder and archive API",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		cfg.ScheduleFile = filepath.Join(cfg.DataDir, "schedule.csv")
		for _, d := range []string{
			filepath.Join(cfg.DataDir, "recording"),
			filepath.Join(cfg.DataDir, "publish"),
			filepath.Join(cfg.DataDir, "live"),
			filepath.Join(cfg.DataDir, "archive"),
		} {
			if err := os.MkdirAll(d, 0755); err != nil {
				return err
			}
		}
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfg.DataDir, "data-dir", "./data", "Data directory")
	rootCmd.PersistentFlags().StringVar(&cfg.StreamURL, "stream-url", cfg.StreamURL, "Icecast stream URL")
	rootCmd.PersistentFlags().StringVar(&cfg.ScheduleURL, "schedule-url", cfg.ScheduleURL, "Schedule CSV URL")
	rootCmd.PersistentFlags().StringVar(&cfg.Bind, "bind", cfg.Bind, "API listen address")
	rootCmd.PersistentFlags().StringVar(&cfg.TZ, "tz", cfg.TZ, "Local timezone")
	rootCmd.PersistentFlags().IntVar(&cfg.ArchiveDays, "archive-days", cfg.ArchiveDays, "Days to keep published shows")
	rootCmd.PersistentFlags().BoolVarP(&cfg.Quiet, "quiet", "q", false, "Suppress output, only showing errors")
	rootCmd.PersistentFlags().BoolVarP(&cfg.Verbose, "verbose", "v", false, "show verbose output")
	rootCmd.PersistentFlags().DurationVar(&cfg.LiveScanInterval, "live-scan-interval", cfg.LiveScanInterval, "How often to rescan the live/ directory (0 = disabled)")
}

func Execute() error {
	return rootCmd.Execute()
}
