// Package cli implements the command line interface: flags, configuration (flag > environment variable >
// config file > default), logging setup and the import run.
package cli

import (
	"context"

	"github.com/spf13/cobra"
)

const shortCommandDescription = "Sse-BelMngr-Hermine analyzes local documents " +
	"using Azure® AI and imports the data into the BelegManager of SteuerSparErklärung®"

// BuildInfo describes the running binary, printed by --version.
type BuildInfo struct {
	// Version is the release version, e.g. 1.2.3.
	Version string
	// Commit is the VCS revision the binary was built from.
	Commit string
	// Date is the build or commit date.
	Date string
}

// runFunc runs the command with the resolved configuration.
type runFunc func(ctx context.Context, cmd *cobra.Command, cfg Config) error

// Execute runs the root command with the arguments of the process and returns the exit code.
func Execute(ctx context.Context, info BuildInfo) int {
	//nolint:contextcheck // RunE passes cmd.Context(), which is ctx
	if err := NewRootCommand(info).ExecuteContext(ctx); err != nil {
		return 1
	}

	return 0
}

// NewRootCommand returns the root command.
func NewRootCommand(info BuildInfo) *cobra.Command {
	return newRootCommand(info, runImport)
}

func newRootCommand(info BuildInfo, run runFunc) *cobra.Command {
	cfg := &Config{}
	cmd := &cobra.Command{
		Use:          "Sse-BelMngr-Hermine",
		Short:        shortCommandDescription,
		Version:      info.String(),
		SilenceUsage: true,
	}
	cmd.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	documentsDir, err := userDocumentsDir()
	if err != nil {
		cmd.PrintErrln("Warning: Error determining the user's documents directory: ", err)
		documentsDir = ""
	}
	registerFlags(cmd.Flags(), cfg, documentsDir)
	cobra.CheckErr(cmd.MarkFlagRequired(flagDIKey))
	cobra.CheckErr(cmd.MarkFlagRequired(flagDIEndpoint))

	cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if err := loadDotEnv(); err != nil {
			cmd.PrintErrln("Warning: Error loading .env file: ", err)
		}
		if err := resolveConfig(cmd.Flags(), cfg.ConfigFile); err != nil {
			return err
		}

		return cfg.validate()
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return run(cmd.Context(), cmd, *cfg)
	}

	return cmd
}
