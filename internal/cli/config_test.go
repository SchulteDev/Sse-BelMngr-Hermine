package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
)

// isolateEnvironment runs the test in an empty working directory (no .env), with a fresh home directory and
// without configuration environment variables, and returns a data directory containing a BelegManager database
// file.
func isolateEnvironment(t *testing.T) string {
	t.Helper()

	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DOCUMENTS_DIR", "")
	configEnvVars := []string{
		"FILES_TO_IMPORT_GLOB", "BELEG_MANAGER_DATA_DIRECTORY", "KEEP_BACKUPS",
		"DI_KEY", "DI_ENDPOINT", "CONCURRENCY", "DI_TIMEOUT", "LOG_LEVEL",
	}
	for _, name := range configEnvVars {
		t.Setenv(name, "")
	}

	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, belegmanager.DatabaseFileName), nil, 0o600))

	return dataDir
}

// executeForConfig executes the root command with args and returns the configuration it would run with.
func executeForConfig(t *testing.T, args ...string) (Config, error) {
	t.Helper()

	var resolved Config
	cmd := newRootCommand(BuildInfo{}, func(_ context.Context, _ *cobra.Command, cfg Config) error {
		resolved = cfg
		return nil
	})
	cmd.SetArgs(args)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	return resolved, cmd.ExecuteContext(t.Context())
}

func TestConfig_precedence(t *testing.T) {
	dataDir := isolateEnvironment(t)
	requiredFlags := []string{"--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir}

	t.Run("default", func(t *testing.T) {
		cfg, err := executeForConfig(t, requiredFlags...)

		require.NoError(t, err)
		assert.Equal(t, defaultConcurrency, cfg.Concurrency)
		assert.Equal(t, defaultDITimeout, cfg.DITimeout)
		assert.Equal(t, 0, cfg.KeepBackups, "all backups are kept by default")
		assert.Equal(t, "info", cfg.LogLevel)
		documentsDir, docErr := userDocumentsDir()
		require.NoError(t, docErr)
		assert.Equal(t, filepath.Join(documentsDir, "BelegManager-Import", "**", "*.{jpg,JPG,pdf,PDF,png,PNG,tif,TIF,tiff,TIFF}"), cfg.FilesToImportGlob)
	})

	t.Run("environment over default", func(t *testing.T) {
		t.Setenv("DI_KEY", "key-from-env")
		t.Setenv("DI_ENDPOINT", "https://env.example")
		t.Setenv("BELEG_MANAGER_DATA_DIRECTORY", dataDir)
		t.Setenv("FILES_TO_IMPORT_GLOB", "/invoices/*.pdf")
		t.Setenv("CONCURRENCY", "5")
		t.Setenv("DI_TIMEOUT", "2m")
		t.Setenv("KEEP_BACKUPS", "4")
		t.Setenv("LOG_LEVEL", "debug")

		cfg, err := executeForConfig(t)

		require.NoError(t, err)
		assert.Equal(t, Config{
			FilesToImportGlob:   "/invoices/*.pdf",
			BelegManagerDataDir: dataDir,
			KeepBackups:         4,
			DIKey:               "key-from-env",
			DIEndpoint:          "https://env.example",
			Concurrency:         5,
			DITimeout:           2 * time.Minute,
			LogLevel:            "debug",
		}, cfg)
	})

	t.Run("flag over environment", func(t *testing.T) {
		t.Setenv("DI_KEY", "key-from-env")
		t.Setenv("CONCURRENCY", "5")
		t.Setenv("KEEP_BACKUPS", "4")

		cfg, err := executeForConfig(t, "--di-key", "key-from-flag", "--di-endpoint", "e",
			"--beleg-manager-data-directory", dataDir, "--concurrency", "6", "-l", "trace")

		require.NoError(t, err)
		assert.Equal(t, "key-from-flag", cfg.DIKey)
		assert.Equal(t, 6, cfg.Concurrency)
		assert.Equal(t, "trace", cfg.LogLevel)
		assert.Equal(t, 4, cfg.KeepBackups, "not given as flag, from the environment")
	})

	t.Run("empty environment variable counts as not set", func(t *testing.T) {
		t.Setenv("CONCURRENCY", "")

		cfg, err := executeForConfig(t, requiredFlags...)

		require.NoError(t, err)
		assert.Equal(t, defaultConcurrency, cfg.Concurrency)
	})
}

func TestConfig_dotEnv(t *testing.T) {
	dataDir := isolateEnvironment(t)
	dotEnv := "DI_KEY=key-from-dotenv\nDI_ENDPOINT=https://dotenv.example\nCONCURRENCY=7\n" +
		"BELEG_MANAGER_DATA_DIRECTORY='" + dataDir + "'\n"
	require.NoError(t, os.WriteFile(".env", []byte(dotEnv), 0o600))
	// godotenv.Load sets the variables in the process environment; restore them after the test.
	for _, name := range []string{"DI_KEY", "DI_ENDPOINT", "CONCURRENCY", "BELEG_MANAGER_DATA_DIRECTORY"} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	t.Setenv("DI_ENDPOINT", "https://env.example")

	cfg, err := executeForConfig(t)

	require.NoError(t, err)
	assert.Equal(t, "key-from-dotenv", cfg.DIKey, "loaded from .env")
	assert.Equal(t, 7, cfg.Concurrency, "loaded from .env")
	assert.Equal(t, dataDir, cfg.BelegManagerDataDir, "loaded from .env")
	assert.Equal(t, "https://env.example", cfg.DIEndpoint, "already set in the environment, wins over .env")
}

func TestConfig_invalidEnvironmentValues(t *testing.T) {
	dataDir := isolateEnvironment(t)
	t.Setenv("CONCURRENCY", "many")
	t.Setenv("DI_TIMEOUT", "soon")

	_, err := executeForConfig(t, "--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir)

	require.ErrorContains(t, err, `environment variable CONCURRENCY: invalid argument "many" for "--concurrency"`)
	require.ErrorContains(t, err, `environment variable DI_TIMEOUT: invalid argument "soon" for "--di-timeout"`)
}

func TestConfig_removedConfigFlag(t *testing.T) {
	for _, args := range [][]string{{"--config", "hermine.yaml"}, {"-c", "hermine.yaml"}} {
		t.Run(args[0], func(t *testing.T) {
			dataDir := isolateEnvironment(t)

			_, err := executeForConfig(t, append(args, "--di-key", "k", "--di-endpoint", "e",
				"--beleg-manager-data-directory", dataDir)...)

			require.ErrorIs(t, err, errConfigFlagRemoved)
			require.ErrorContains(t, err, "--config is no longer supported")
		})
	}
}

func TestConfig_configFlagIsHidden(t *testing.T) {
	isolateEnvironment(t)
	cmd := NewRootCommand(BuildInfo{})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--help"})

	require.NoError(t, cmd.ExecuteContext(t.Context()))
	assert.Contains(t, out.String(), "--di-key")
	assert.NotContains(t, out.String(), "--config")
}

func TestConfig_unrelatedEnvironmentVariablesAreIgnored(t *testing.T) {
	dataDir := isolateEnvironment(t)
	t.Setenv("HELP", "yes")
	t.Setenv("VERSION", "1.2.3")
	t.Setenv("CONFIG", "hermine.yaml")

	_, err := executeForConfig(t, "--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir)

	require.NoError(t, err)
}

func TestConfig_requiredFlagsFromEnvironment(t *testing.T) {
	dataDir := isolateEnvironment(t)
	t.Setenv("DI_KEY", "key-from-env")
	t.Setenv("DI_ENDPOINT", "https://env.example")
	t.Setenv("BELEG_MANAGER_DATA_DIRECTORY", dataDir)

	cfg, err := executeForConfig(t)

	require.NoError(t, err)
	assert.Equal(t, "key-from-env", cfg.DIKey)
	assert.Equal(t, "https://env.example", cfg.DIEndpoint)
}

func TestConfig_missingRequiredFlags(t *testing.T) {
	dataDir := isolateEnvironment(t)

	_, err := executeForConfig(t, "--beleg-manager-data-directory", dataDir)

	require.ErrorContains(t, err, `required flag(s) "di-endpoint", "di-key" not set`)
}

func TestConfig_validation(t *testing.T) {
	dataDir := isolateEnvironment(t)

	_, err := executeForConfig(t, "--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir,
		"--concurrency", "0", "--di-timeout", "0s", "--keep-backups", "-1")
	require.ErrorContains(t, err, "--concurrency must be at least 1")
	require.ErrorContains(t, err, "--di-timeout must be positive")
	require.ErrorContains(t, err, "--keep-backups must not be negative")

	_, err = executeForConfig(t, "--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", t.TempDir())
	require.ErrorContains(t, err, "BelegManager database file")
}

func Test_applyEnvironment_returnsInvalidValueError(t *testing.T) {
	t.Setenv("HERMINE_TEST_INT_FLAG", "not-a-number")
	t.Setenv("HERMINE_TEST_STRING_FLAG", "from-env")

	var intValue int
	var stringValue string
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.IntVar(&intValue, "hermine-test-int-flag", 1, "")
	flags.StringVar(&stringValue, "hermine-test-string-flag", "default", "")

	err := applyEnvironment(flags)

	require.ErrorContains(t, err, "HERMINE_TEST_INT_FLAG")
	assert.Equal(t, 1, intValue)
	assert.Equal(t, "from-env", stringValue, "valid values are still applied")
	assert.True(t, flags.Lookup("hermine-test-string-flag").Changed, "set from the environment counts as given")
}

func Test_loadDotEnv_missingFileIsNoError(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, loadDotEnv())
}

func Test_loadDotEnv_setsEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HERMINE_TEST_DOTENV", "")
	require.NoError(t, os.Unsetenv("HERMINE_TEST_DOTENV"))
	require.NoError(t, os.WriteFile(".env", []byte("HERMINE_TEST_DOTENV=from-dotenv\n"), 0o600))

	require.NoError(t, loadDotEnv())
	assert.Equal(t, "from-dotenv", os.Getenv("HERMINE_TEST_DOTENV"))
}

func Test_loadDotEnv_unreadableFile(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir(".env", 0o700))

	assert.Error(t, loadDotEnv())
}

func TestConfig_dotEnvWarning(t *testing.T) {
	tests := []struct {
		name        string
		setUp       func(t *testing.T)
		wantWarning bool
	}{
		{name: "no .env", setUp: func(*testing.T) {}, wantWarning: false},
		{name: "valid .env", setUp: func(t *testing.T) {
			t.Helper()
			require.NoError(t, os.WriteFile(".env", []byte("LOG_LEVEL=debug\n"), 0o600))
		}, wantWarning: false},
		{name: "unreadable .env", setUp: func(t *testing.T) {
			t.Helper()
			require.NoError(t, os.Mkdir(".env", 0o700))
		}, wantWarning: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := isolateEnvironment(t)
			tt.setUp(t)
			var stderr bytes.Buffer
			cmd := newRootCommand(BuildInfo{}, func(context.Context, *cobra.Command, Config) error { return nil })
			cmd.SetArgs(requiredArgs(dataDir))
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&stderr)

			require.NoError(t, cmd.ExecuteContext(t.Context()))
			if tt.wantWarning {
				assert.Contains(t, stderr.String(), "Warning: Error loading .env file")
			} else {
				assert.Empty(t, stderr.String())
			}
		})
	}
}
