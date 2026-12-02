package cmd

import (
	"fmt"

	"wrir-recorder/internal/storage"

	"github.com/spf13/cobra"
)

var liveScanCmd = &cobra.Command{
	Use:   "live-scan",
	Short: "Manually scan the live/ directory and print what was found",
	RunE: func(cmd *cobra.Command, args []string) error {
		store := storage.NewFS(cfg.DataDir)
		if err := store.Load(); err != nil {
			return err
		}

		fmt.Printf("Scanning: %s/live/\n", cfg.DataDir)
		if err := store.RescanLive(); err != nil {
			return err
		}

		artists := store.LiveArtists()
		fmt.Printf("Found %d live tracks, %d unique artists\n", len(store.LiveTracks("", "", "")), len(artists))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(liveScanCmd)
}
