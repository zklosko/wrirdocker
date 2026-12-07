package cmd

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"wrir-recorder/internal/api"
	"wrir-recorder/internal/recorder"
	"wrir-recorder/internal/schedule"
	"wrir-recorder/internal/storage"

	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run the stream recorder and API server together",
	RunE: func(cmd *cobra.Command, args []string) error {
		loc, err := time.LoadLocation(cfg.TZ)
		if err != nil {
			return err
		}

		store := storage.NewFS(cfg.DataDir)
		if err := store.Load(); err != nil {
			return err
		}

		// IMMEDIATE scans at startup
		if err := store.RescanLive(); err != nil {
			fmt.Printf("[init] live scan failed: %v\n", err)
		}
		store.RescanPublish()

		if _, err := schedule.FetchAndParse(cfg.ScheduleURL, cfg.ScheduleFile); err != nil {
			fmt.Printf("[init] schedule fetch failed (will retry): %v\n", err)
		}

		level := 1
		switch {
		case cfg.Quiet:
			level = 0
		case cfg.Verbose:
			level = 2
		}

		mgr := recorder.NewManager(
			cfg.DataDir, cfg.StreamURL, cfg.ScheduleURL, cfg.ScheduleFile,
			cfg.TZ, store, level,
		)
		mgr.Start()
		defer mgr.Stop()

		clean := recorder.NewCleaner(cfg.DataDir, cfg.ArchiveDays, store)
		go func() {
			t := time.NewTicker(60 * time.Minute)
			defer t.Stop()
			for now := range t.C {
				clean.Tick(now)
			}
		}()

		// LIVE SCAN BACKGROUND JOB
		if cfg.LiveScanInterval > 0 {
			go func() {
				fmt.Printf("[live-scan] background ticker every %s\n", cfg.LiveScanInterval)
				t := time.NewTicker(cfg.LiveScanInterval)
				defer t.Stop()
				for range t.C {
					if err := store.RescanLive(); err != nil {
						fmt.Printf("[live-scan] error: %v\n", err)
					}
				}
			}()
		}

		if cfg.Quiet {
			go runQuietPrinter(mgr, loc)
		}

		srv := api.NewServer(store)
		fmt.Printf("[api] listening on %s\n", cfg.Bind)
		return http.ListenAndServe(cfg.Bind, srv.Routes())
	},
}

func runQuietPrinter(mgr *recorder.Manager, loc *time.Location) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		st := mgr.Status(time.Now().In(loc))
		printStatusLine(st)
	}
}

func printStatusLine(st recorder.StatusInfo) {
	var b strings.Builder
	b.WriteString("\r\033[2K") // carriage return + clear entire line

	if st.Current != nil {
		title := truncate(st.Current.Slot.Title, 26)
		end := st.Current.End.Format("15:04")

		remaining := st.Current.End.Sub(st.Now)
		if remaining < 0 {
			remaining = 0
		}
		mins := int(remaining.Minutes())
		secs := int(remaining.Seconds()) % 60
		timeLeft := fmt.Sprintf("%dm%02ds", mins, secs)

		if st.Recording {
			fmt.Fprintf(&b, "%s  ▶ %-26s (%s left)", st.Now.Format("15:04:05"), title, timeLeft)
		} else {
			fmt.Fprintf(&b, "%s  ○ %-26s (ends %s)", st.Now.Format("15:04:05"), title, end)
		}
	} else {
		fmt.Fprintf(&b, "%s  — idle", st.Now.Format("15:04:05"))
	}

	if st.Next != nil {
		nextTitle := truncate(st.Next.Slot.Title, 26)
		fmt.Fprintf(&b, "  ▷ %-26s @ %s", nextTitle, st.Next.Start.Format("15:04"))
	}

	fmt.Print(b.String())
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func init() {
	rootCmd.AddCommand(runCmd)
}
