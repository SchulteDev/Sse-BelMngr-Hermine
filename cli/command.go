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
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const shortCommandDescription = "Sse-BelMngr-Hermine analyzes local documents " +
	"using Azure® AI and imports the data into the BelegManager of SteuerSparErklärung®"

const defaultBelegManagerImportPath = "BelegManager-Import"

const (
	defaultConcurrency = 2
	defaultDITimeout   = 5 * time.Minute
	defaultKeepBackups = 0
)

var cmdConfigFile string

var Command = &cobra.Command{
	Short:        shortCommandDescription,
	SilenceUsage: true,
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		if initErr := initConfiguration(); initErr != nil {
			return initErr
		}
		if bindErr := bindFlags(cmd); bindErr != nil {
			return bindErr
		}

		return nil
	},
	PreRunE: validateCliArguments,
	RunE:    run,
}

func init() {
	if err := loadDotEnv(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "Warning: Error loading .env file: ", err)
	}

	Command.PersistentFlags().StringVarP(&cmdConfigFile, "config", "c", "", "Config file path")

	if err := createApplicationFlags(); err != nil {
		panic(fmt.Errorf("not able to create application flag: %w", err))
	}

	createLoggingFlags()
}

// loadDotEnv loads a .env file from the working directory, if there is one.
func loadDotEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

func createApplicationFlags() error {
	createBelegManagerFlags()

	persistentFlags := Command.PersistentFlags()

	persistentFlags.StringVar(&diKeyCliArgument, "di-key", "", "Azure AI Document Intelligence key")
	if err := Command.MarkPersistentFlagRequired("di-key"); err != nil {
		return err
	}

	persistentFlags.StringVar(&diEndpointCliArgument, "di-endpoint", "", "Azure AI Document Intelligence endpoint")
	if err := Command.MarkPersistentFlagRequired("di-endpoint"); err != nil {
		return err
	}

	persistentFlags.IntVar(&concurrencyCliArgument, "concurrency", defaultConcurrency,
		"Maximum number of documents analyzed concurrently")
	persistentFlags.DurationVar(&diTimeoutCliArgument, "di-timeout", defaultDITimeout,
		"Maximum duration for analyzing one document with Azure AI Document Intelligence")

	return nil
}

func createBelegManagerFlags() {
	documentsDir, err := userDocumentsDir()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "Warning: Error determining the user's documents directory: ", err)
		documentsDir = ""
	}

	/*
		   supportedFileTypes specifies the file types which can be imported
			- belegManager supports jpg, tiff, bmp, png, gif, xpm, tif, pdf
			- document intelligence supports jfif, pjp, jpg, pjepg, jepg, pdf, png, tif, tiff
	*/
	supportedFileTypes := []string{"jpg", "JPG", "pdf", "PDF", "png", "PNG", "tif", "TIF", "tiff", "TIFF"}
	supportedFileTypesAsGlob := "*.{" + strings.Join(supportedFileTypes, ",") + "}"
	filesToImportDefaultGlob :=
		filepath.Join(documentsDir, defaultBelegManagerImportPath, "**", supportedFileTypesAsGlob)
	Command.
		PersistentFlags().
		StringVarP(
			&filesToImportGlobCliArgument,
			"files-to-import-glob",
			"f",
			filesToImportDefaultGlob,
			"Glob pattern identifying the documents to import",
		)
	viper.SetDefault("files-to-import-glob", filesToImportDefaultGlob)

	belegManagerHome := filepath.Join(documentsDir, "BelegManager-Daten")
	Command.
		PersistentFlags().
		StringVar(
			&belegManagerDirectoryCliArgument,
			"beleg-manager-data-directory",
			belegManagerHome,
			"Path to the BelegManager data",
		)
	viper.SetDefault("beleg-manager-data-directory", belegManagerDirectoryCliArgument)

	Command.
		PersistentFlags().
		IntVar(
			&keepBackupsCliArgument,
			"keep-backups",
			defaultKeepBackups,
			"Number of BelegManager database backups to keep, older ones are deleted (0 keeps all backups)",
		)
}

func createLoggingFlags() {
	persistentFlags := Command.PersistentFlags()

	persistentFlags.StringVarP(
		&logLevelCliArgument,
		"log-level",
		"l",
		"info",
		"Log level (trace, debug, info, warn, error, fatal, panic)",
	)
	viper.SetDefault("log-level", logrus.InfoLevel.String())
}

// envKeyReplacer maps flag names to environment variable names, e.g. di-key to DI_KEY.
var envKeyReplacer = strings.NewReplacer("-", "_")

func initConfiguration() error {
	viper.SetEnvKeyReplacer(envKeyReplacer)
	viper.AutomaticEnv()

	if cmdConfigFile == "" {
		return nil
	}
	viper.SetConfigFile(cmdConfigFile)

	if err := viper.ReadInConfig(); err != nil {
		return fmt.Errorf("failed to read config file %q: %w", cmdConfigFile, err)
	}
	fmt.Println("Using config file", viper.ConfigFileUsed())

	return nil
}

// Config value can be set via ENV, configFile or as command line argument.
func bindFlags(cmd *cobra.Command) error {
	var errs []error
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if err := viper.BindPFlag(f.Name, f); err != nil {
			errs = append(errs, fmt.Errorf("failed to bind flag %q: %w", f.Name, err))
			return
		}

		if !f.Changed && viper.IsSet(f.Name) {
			val := viper.Get(f.Name)
			if err := cmd.Flags().Set(f.Name, fmt.Sprintf("%v", val)); err != nil {
				errs = append(errs, fmt.Errorf("invalid value %q for %q: %w", val, f.Name, err))
			}
		}
	})

	return errors.Join(errs...)
}
