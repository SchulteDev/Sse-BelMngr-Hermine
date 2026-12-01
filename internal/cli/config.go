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
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
)

const defaultBelegManagerImportPath = "BelegManager-Import"

const (
	defaultConcurrency = 2
	defaultDITimeout   = 5 * time.Minute
	defaultKeepBackups = 0
	defaultLogLevel    = "info"
)

// Flag names; they are also the keys in the config file and, upper-cased with "-" replaced by "_",
// the names of the environment variables.
const (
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
	// ConfigFile is the path of the config file, empty if none is used.
	ConfigFile string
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
func registerFlags(flags *pflag.FlagSet, cfg *Config, documentsDir string) {
	/*
		   supportedFileTypes specifies the file types which can be imported
			- belegManager supports jpg, tiff, bmp, png, gif, xpm, tif, pdf
			- document intelligence supports jfif, pjp, jpg, pjepg, jepg, pdf, png, tif, tiff
	*/
	supportedFileTypes := []string{"jpg", "JPG", "pdf", "PDF", "png", "PNG", "tif", "TIF", "tiff", "TIFF"}
	supportedFileTypesAsGlob := "*.{" + strings.Join(supportedFileTypes, ",") + "}"
	filesToImportDefaultGlob := filepath.Join(documentsDir, defaultBelegManagerImportPath, "**", supportedFileTypesAsGlob)

	flags.StringVarP(&cfg.ConfigFile, flagConfig, "c", "", "Config file path")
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
}

// loadDotEnv loads a .env file from the working directory into the environment, if there is one.
// Variables already set in the environment are not overridden.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// resolveConfig applies environment variables and the config file to the flags that were not set on the
// command line, so that the precedence is flag > environment variable > config file > default.
func resolveConfig(flags *pflag.FlagSet, configFile string) error {
	v := newViper()

	if configFile != "" {
		v.SetConfigFile(configFile)
		if err := v.ReadInConfig(); err != nil {
			return fmt.Errorf("failed to read config file %q: %w", configFile, err)
		}
	}

	return bindFlags(v, flags)
}

// newViper returns a viper instance reading environment variables named after the keys, e.g. DI_KEY for di-key.
func newViper() *viper.Viper {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	return v
}

// bindFlags sets every flag not given on the command line to the value v has for it (environment variable or
// config file). Invalid values are reported, valid ones are applied nevertheless.
func bindFlags(v *viper.Viper, flags *pflag.FlagSet) error {
	var errs []error
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Name == flagConfig {
			// The config file is read before binding; a CONFIG environment variable (a very generic name)
			// or a "config" key in the file would only change the reported path, not what was read.
			return
		}
		if err := v.BindPFlag(f.Name, f); err != nil {
			errs = append(errs, fmt.Errorf("failed to bind flag %q: %w", f.Name, err))
			return
		}

		if !f.Changed && v.IsSet(f.Name) {
			val := v.Get(f.Name)
			if err := flags.Set(f.Name, fmt.Sprintf("%v", val)); err != nil {
				errs = append(errs, fmt.Errorf("invalid value %q for %q: %w", val, f.Name, err))
			}
		}
	})

	return errors.Join(errs...)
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
