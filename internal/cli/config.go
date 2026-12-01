package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
)

const defaultBelegManagerImportPath = "BelegManager-Import"

const (
	defaultConcurrency = 2
	defaultDITimeout   = 5 * time.Minute
	defaultKeepBackups = 0
	defaultLogLevel    = "info"
)

// Flag names; upper-cased with "-" replaced by "_", they are also the names of the environment variables.
const (
	// flagConfig is the removed --config option, kept hidden to fail with a clear error.
	flagConfig              = "config"
	flagFilesToImportGlob   = "files-to-import-glob"
	flagBelegManagerDataDir = "beleg-manager-data-directory"
	flagKeepBackups         = "keep-backups"
	flagDIKey               = "di-key"
	flagDIEndpoint          = "di-endpoint"
	flagConcurrency         = "concurrency"
	flagDITimeout           = "di-timeout"
	flagLogLevel            = "log-level"
)

// Config is the resolved configuration of a run.
type Config struct {
	// FilesToImportGlob is the glob pattern (with ** support) of the files to import.
	FilesToImportGlob string
	// BelegManagerDataDir is the BelegManager data directory containing BelegManager.db4.
	BelegManagerDataDir string
	// KeepBackups is the number of database backups to keep, 0 keeps all.
	KeepBackups int
	// DIKey is the Azure AI Document Intelligence key.
	DIKey string
	// DIEndpoint is the Azure AI Document Intelligence endpoint.
	DIEndpoint string
	// Concurrency is the maximum number of documents analyzed concurrently.
	Concurrency int
	// DITimeout is the maximum duration for analyzing one document.
	DITimeout time.Duration
	// LogLevel is one of trace, debug, info, warn, error, fatal, panic.
	LogLevel string
}

// registerFlags defines the flags on flags, bound to the fields of cfg.
// The removed --config flag is registered hidden and is not bound to cfg; see errConfigFlagRemoved.
func registerFlags(flags *pflag.FlagSet, cfg *Config, documentsDir string) {
	/*
		   supportedFileTypes specifies the file types which can be imported
			- belegManager supports jpg, tiff, bmp, png, gif, xpm, tif, pdf
			- document intelligence supports jfif, pjp, jpg, pjepg, jepg, pdf, png, tif, tiff
	*/
	supportedFileTypes := []string{"jpg", "JPG", "pdf", "PDF", "png", "PNG", "tif", "TIF", "tiff", "TIFF"}
	supportedFileTypesAsGlob := "*.{" + strings.Join(supportedFileTypes, ",") + "}"
	filesToImportDefaultGlob := filepath.Join(documentsDir, defaultBelegManagerImportPath, "**", supportedFileTypesAsGlob)

	flags.StringVarP(&cfg.FilesToImportGlob, flagFilesToImportGlob, "f", filesToImportDefaultGlob,
		"Glob pattern identifying the documents to import")
	flags.StringVar(&cfg.BelegManagerDataDir, flagBelegManagerDataDir, filepath.Join(documentsDir, "BelegManager-Daten"),
		"Path to the BelegManager data")
	flags.IntVar(&cfg.KeepBackups, flagKeepBackups, defaultKeepBackups,
		"Number of BelegManager database backups to keep, older ones are deleted (0 keeps all backups)")
	flags.StringVar(&cfg.DIKey, flagDIKey, "", "Azure AI Document Intelligence key")
	flags.StringVar(&cfg.DIEndpoint, flagDIEndpoint, "", "Azure AI Document Intelligence endpoint")
	flags.IntVar(&cfg.Concurrency, flagConcurrency, defaultConcurrency,
		"Maximum number of documents analyzed concurrently")
	flags.DurationVar(&cfg.DITimeout, flagDITimeout, defaultDITimeout,
		"Maximum duration for analyzing one document with Azure AI Document Intelligence")
	flags.StringVarP(&cfg.LogLevel, flagLogLevel, "l", defaultLogLevel,
		"Log level (trace, debug, info, warn, error, fatal, panic)")

	flags.StringP(flagConfig, "c", "", "Removed, set the options as environment variables or in a .env file")
	cobra.CheckErr(flags.MarkHidden(flagConfig))
}

// loadDotEnv loads a .env file from the working directory into the environment, if there is one.
// Variables already set in the environment are not overridden.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// errConfigFlagRemoved is returned if the removed --config/-c flag is used.
var errConfigFlagRemoved = errors.New("--config is no longer supported: " +
	"set the options as environment variables or in a .env file in the working directory")

// applyEnvironment sets every flag not given on the command line to the value of its environment variable (the
// flag name upper-cased with "-" replaced by "_", e.g. DI_KEY for di-key), so that the precedence is
// flag > environment variable > default. An empty environment variable counts as not set. Setting a flag marks
// it as changed, so required flags can be satisfied by the environment. Invalid values are reported together,
// valid ones are applied nevertheless. Cobra's --help and --version and the removed --config are skipped, so
// generic variables such as VERSION or CONFIG set for other tools do not interfere.
func applyEnvironment(flags *pflag.FlagSet) error {
	var errs []error
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Changed || f.Name == "help" || f.Name == "version" || f.Name == flagConfig {
			return
		}
		name := envVarName(f.Name)
		value := os.Getenv(name)
		if value == "" {
			return
		}
		if err := flags.Set(f.Name, value); err != nil {
			errs = append(errs, fmt.Errorf("environment variable %s: %w", name, err))
		}
	})

	return errors.Join(errs...)
}

// envVarName returns the name of the environment variable for the flag name, e.g. DI_KEY for di-key.
func envVarName(flagName string) string {
	return strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

// validate checks the value ranges and that the BelegManager database exists.
func (c *Config) validate() error {
	var errs []error
	if c.Concurrency < 1 {
		errs = append(errs, fmt.Errorf("--concurrency must be at least 1, is %d", c.Concurrency))
	}
	if c.DITimeout <= 0 {
		errs = append(errs, fmt.Errorf("--di-timeout must be positive, is %s", c.DITimeout))
	}
	if c.KeepBackups < 0 {
		errs = append(errs, fmt.Errorf("--keep-backups must not be negative, is %d", c.KeepBackups))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	dbFilePath := filepath.Join(c.BelegManagerDataDir, belegmanager.DatabaseFileName)
	if _, err := os.Stat(dbFilePath); err != nil {
		return fmt.Errorf("BelegManager database file %q not accessible: %w", dbFilePath, err)
	}

	return nil
}
