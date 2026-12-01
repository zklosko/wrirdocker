package cmd

import (
	"fmt"
	"net/http"

	"wrir-recorder/internal/api"
	"wrir-recorder/internal/storage"

	"github.com/spf13/cobra"
)

var apiCmd = &cobra.Command{
	Use:   "api",
	Short: "Run the REST API only (no recorder)",
	RunE: func(cmd *cobra.Command, args []string) error {
		store := storage.NewFS(cfg.DataDir)
		if err := store.Load(); err != nil {
			return err
		}
		srv := api.NewServer(store)
		fmt.Printf("[api] listening on %s\n", cfg.Bind)
		return http.ListenAndServe(cfg.Bind, srv.Routes())
	},
}

func init() {
	rootCmd.AddCommand(apiCmd)
}
