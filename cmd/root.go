package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "dafcli",
	Short: "CLI for Datafordeler — Danish grunddata via GraphQL",
	Long: `dafcli queries Klimadatastyrelsen's Datafordeler platform via the
modern GraphQL stack (graphql.datafordeler.dk).

Subcommands wrap MAT (Matriklen2), BBR (buildings), and the unauthenticated
Adressevælger address search. EJF, DAGI, and full DAR coverage to follow.

Auth: set DAF_API_KEY in the environment, or store it in macOS
Keychain as service "dafcli" / account "DAF_API_KEY".`,
	// Past argument parsing, a failure is not a usage mistake.
	PersistentPreRun: func(cmd *cobra.Command, args []string) { cmd.SilenceUsage = true },
}

// SetVersion wires the release version injected at build time
// (goreleaser sets -X main.version) into the root command, which gives
// cobra's built-in --version flag. Without it the ldflag is a no-op and
// there is no way to tell which build is installed.
func SetVersion(v string) {
	rootCmd.Version = v
}

// Execute is the entry point used by main.go.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
