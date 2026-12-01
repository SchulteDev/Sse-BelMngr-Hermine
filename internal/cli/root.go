// Package cli implements the command line interface: flags, configuration (flag > environment variable,
// also from a .env file > default), logging setup and the import run.
package cli

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"
)

const shortCommandDescription = "Sse-BelMngr-Hermine analyzes local documents " +
	"using Azure® AI and imports the data into the BelegManager of SteuerSparErklärung®"

// BuildInfo is printed by --version.
type BuildInfo struct {
	Version string
	Commit  string
	// Date is the build or commit date.
	Date string
}

type runFunc func(ctx context.Context, cmd *cobra.Command, cfg Config) error

const (
	exitOK             = 0
	exitError          = 1
	exitImportFailures = 2
)

// Execute takes args without the program name.
func Execute(ctx context.Context, info BuildInfo, args []string, out, errOut io.Writer) int {
	cmd := NewRootCommand(info) //nolint:contextcheck // RunE passes cmd.Context(), which is ctx
	cmd.SetArgs(args)
	cmd.SetOut(out)
	cmd.SetErr(errOut)

	return exitCode(cmd.ExecuteContext(ctx))
}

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
	options := registerFlags(cmd.Flags(), cfg, documentsDir)
	cobra.CheckErr(cmd.MarkFlagRequired(flagDIKey))
	cobra.CheckErr(cmd.MarkFlagRequired(flagDIEndpoint))

	cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if err := loadDotEnv(); err != nil {
			cmd.PrintErrln("Warning: Error loading .env file: ", err)
		}
		if err := applyEnvironment(cmd.Flags(), options); err != nil {
			return err
		}

		return cfg.validate()
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return run(cmd.Context(), cmd, *cfg)
	}

	return cmd
}
