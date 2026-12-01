package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/pflag"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
)

const defaultBelegManagerImportPath = "BelegManager-Import"

const (
	defaultConcurrency = 2
	defaultDITimeout   = 5 * time.Minute
	defaultKeepBackups = 0
)

// Flag names; upper-cased with "-" replaced by "_", they are also the names of the environment variables.
const (
	flagFilesToImportGlob   = "files-to-import-glob"
	flagBelegManagerDataDir = "beleg-manager-data-directory"
	flagKeepBackups         = "keep-backups"
	flagDIKey               = "di-key"
	flagDIEndpoint          = "di-endpoint"
	flagConcurrency         = "concurrency"
	flagDITimeout           = "di-timeout"
	flagLogLevel            = "log-level"
)

type Config struct {
	// FilesToImportGlob supports **.
	FilesToImportGlob   string
	BelegManagerDataDir string
	// KeepBackups of 0 keeps all backups.
	KeepBackups int
	DIKey       string
	DIEndpoint  string
	Concurrency int
	// DITimeout applies per document.
	DITimeout time.Duration
	LogLevel  slog.Level
}

func registerFlags(flags *pflag.FlagSet, cfg *Config, documentsDir string) []string {
	// The formats both BelegManager and Document Intelligence accept.
	supportedFileTypes := []string{"jpg", "JPG", "jpeg", "JPEG", "pdf", "PDF", "png", "PNG", "tif", "TIF", "tiff", "TIFF"}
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
	flags.TextVarP(&cfg.LogLevel, flagLogLevel, "l", slog.LevelInfo, "Log `level`: debug, info, warn or error")

	// Cobra adds --help and --version only when the command runs, so they are not among the names.
	var names []string
	flags.VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })

	return names
}

// loadDotEnv does not override variables already set in the environment.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// applyEnvironment ignores empty variables; setting a flag marks it changed, so the environment satisfies required flags.
func applyEnvironment(flags *pflag.FlagSet, names []string) error {
	var errs []error
	for _, flagName := range names {
		if flags.Changed(flagName) {
			continue
		}
		name := envVarName(flagName)
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		if err := flags.Set(flagName, value); err != nil {
			errs = append(errs, fmt.Errorf("environment variable %s: %w", name, err))
		}
	}

	return errors.Join(errs...)
}

func envVarName(flagName string) string {
	return strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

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
	// Empty is reported by Cobra's check of the required flags, which runs after this validation.
	if c.DIEndpoint != "" && !isHTTPURL(c.DIEndpoint) {
		errs = append(errs, fmt.Errorf("--di-endpoint must be an http(s) URL like https://<resource>.cognitiveservices.azure.com/, is %q", c.DIEndpoint))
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

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)

	return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http")
}
