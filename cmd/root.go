package cmd

import (
	"fmt"
	"os"

	"ssl-checker/cmd/check"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(versionCmd)
	rootCmd.AddCommand(check.CheckCmd)
}

var rootCmd = &cobra.Command{
	Use:   "ssl-checker",
	Short: "ssl-checker",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("ssl-checker")
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
