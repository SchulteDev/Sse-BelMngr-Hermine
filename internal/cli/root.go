// Package cli implements the command line interface: flags, configuration (flag > environment variable,
// also from a .env file > default), logging setup and the import run.
package cli

import (
	"context"
	"errors"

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

// Exit codes of Execute.
const (
	exitOK = 0
	// exitError means the run failed, e.g. invalid configuration or an inaccessible database.
	exitError = 1
	// exitImportFailures means the run completed, but documents failed to import.
	exitImportFailures = 2
)

// Execute runs the root command with the arguments of the process and returns the exit code: 0 on success,
// 2 if documents failed to import, 1 for any other error.
func Execute(ctx context.Context, info BuildInfo) int {
	//nolint:contextcheck // RunE passes cmd.Context(), which is ctx
	return exitCode(NewRootCommand(info).ExecuteContext(ctx))
}

// exitCode maps the error of the root command to the exit code of the process.
func exitCode(err error) int {
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errImportFailures):
		return exitImportFailures
	default:
		return exitError
	}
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
		if cmd.Flags().Changed(flagConfig) {
			return errConfigFlagRemoved
		}
		if err := loadDotEnv(); err != nil {
			cmd.PrintErrln("Warning: Error loading .env file: ", err)
		}
		if err := applyEnvironment(cmd.Flags()); err != nil {
			return err
		}

		return cfg.validate()
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return run(cmd.Context(), cmd, *cfg)
	}

	return cmd
}
