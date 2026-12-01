package cmd

import (
	"fmt"
	"io"
	"os"

	"wrir-recorder/internal/schedule"

	"github.com/spf13/cobra"
)

var syncFile string

var syncCmd = &cobra.Command{
	Use:   "sync-schedule",
	Short: "Fetch the WRIR schedule and cache it locally",
	RunE: func(cmd *cobra.Command, args []string) error {
		var raw []byte
		var source string

		if syncFile != "" {
			// manual file mode
			if syncFile == "-" {
				var err error
				raw, err = io.ReadAll(os.Stdin)
				if err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
				source = "stdin"
			} else {
				var err error
				raw, err = os.ReadFile(syncFile)
				if err != nil {
					return fmt.Errorf("reading file: %w", err)
				}
				source = syncFile
			}
		} else {
			// network fetch with stale fallback
			text, err := schedule.FetchRaw(cfg.ScheduleURL, cfg.ScheduleFile)
			if err != nil {
				return err
			}
			raw = []byte(text)
			source = cfg.ScheduleURL
		}

		// Validate by parsing (this computes circular-week durations)
		slots := schedule.ParseCSV(string(raw))
		if len(slots) == 0 {
			return fmt.Errorf("no schedule slots parsed from %s", source)
		}
		slots = schedule.CalculateDurations(slots)

		// Persist the raw CSV to the canonical path so the recorder & assembler can find it
		if err := os.WriteFile(cfg.ScheduleFile, raw, 0644); err != nil {
			return fmt.Errorf("writing schedule file: %w", err)
		}

		fmt.Printf("synced %d schedule slots from %s\n", len(slots), source)
		return nil
	},
}

func init() {
	syncCmd.Flags().StringVarP(&syncFile, "file", "f", "", "Import a local CSV file (use '-' for stdin)")
	rootCmd.AddCommand(syncCmd)
}
