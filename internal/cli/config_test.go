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
		"CONFIG", "FILES_TO_IMPORT_GLOB", "BELEG_MANAGER_DATA_DIRECTORY", "KEEP_BACKUPS",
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

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()

	configFile := filepath.Join(t.TempDir(), "hermine.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(content), 0o600))

	return configFile
}

func TestConfig_precedence(t *testing.T) {
	dataDir := isolateEnvironment(t)
	configFile := writeConfigFile(t, `di-key: key-from-config
di-endpoint: https://config.example
concurrency: 3
di-timeout: 90s
keep-backups: 4
log-level: debug
beleg-manager-data-directory: `+dataDir+"\n")

	t.Run("default", func(t *testing.T) {
		cfg, err := executeForConfig(t, "--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir)

		require.NoError(t, err)
		assert.Equal(t, defaultConcurrency, cfg.Concurrency)
		assert.Equal(t, defaultDITimeout, cfg.DITimeout)
		assert.Equal(t, 0, cfg.KeepBackups, "all backups are kept by default")
		assert.Equal(t, "info", cfg.LogLevel)
		documentsDir, docErr := userDocumentsDir()
		require.NoError(t, docErr)
		assert.Equal(t, filepath.Join(documentsDir, "BelegManager-Import", "**", "*.{jpg,JPG,pdf,PDF,png,PNG,tif,TIF,tiff,TIFF}"), cfg.FilesToImportGlob)
	})

	t.Run("config file over default", func(t *testing.T) {
		cfg, err := executeForConfig(t, "--config", configFile)

		require.NoError(t, err)
		assert.Equal(t, "key-from-config", cfg.DIKey)
		assert.Equal(t, "https://config.example", cfg.DIEndpoint)
		assert.Equal(t, 3, cfg.Concurrency)
		assert.Equal(t, 90*time.Second, cfg.DITimeout)
		assert.Equal(t, 4, cfg.KeepBackups)
		assert.Equal(t, "debug", cfg.LogLevel)
		assert.Equal(t, dataDir, cfg.BelegManagerDataDir)
	})

	t.Run("environment over config file", func(t *testing.T) {
		t.Setenv("DI_KEY", "key-from-env")
		t.Setenv("CONCURRENCY", "5")
		t.Setenv("DI_TIMEOUT", "2m")

		cfg, err := executeForConfig(t, "-c", configFile)

		require.NoError(t, err)
		assert.Equal(t, "key-from-env", cfg.DIKey)
		assert.Equal(t, "https://config.example", cfg.DIEndpoint, "not set in the environment")
		assert.Equal(t, 5, cfg.Concurrency)
		assert.Equal(t, 2*time.Minute, cfg.DITimeout)
	})

	t.Run("flag over environment", func(t *testing.T) {
		t.Setenv("DI_KEY", "key-from-env")
		t.Setenv("CONCURRENCY", "5")

		cfg, err := executeForConfig(t, "-c", configFile, "--di-key", "key-from-flag", "--concurrency", "6", "-l", "trace")

		require.NoError(t, err)
		assert.Equal(t, "key-from-flag", cfg.DIKey)
		assert.Equal(t, 6, cfg.Concurrency)
		assert.Equal(t, "trace", cfg.LogLevel)
		assert.Equal(t, 4, cfg.KeepBackups, "from the config file")
	})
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

func TestConfig_unreadableConfigFileIsError(t *testing.T) {
	isolateEnvironment(t)

	_, err := executeForConfig(t, "--config", filepath.Join(t.TempDir(), "does-not-exist.yaml"))

	require.ErrorContains(t, err, "does-not-exist.yaml")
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

func Test_bindFlags_returnsInvalidValueError(t *testing.T) {
	v := newViper()
	t.Setenv("HERMINE_TEST_INT_FLAG", "not-a-number")
	t.Setenv("HERMINE_TEST_STRING_FLAG", "from-env")

	var intValue int
	var stringValue string
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.IntVar(&intValue, "hermine-test-int-flag", 1, "")
	flags.StringVar(&stringValue, "hermine-test-string-flag", "default", "")

	err := bindFlags(v, flags)

	require.ErrorContains(t, err, "hermine-test-int-flag")
	assert.Equal(t, 1, intValue)
	assert.Equal(t, "from-env", stringValue, "valid values are still applied")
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

func TestConfig_configEnvironmentVariableIsIgnored(t *testing.T) {
	dataDir := isolateEnvironment(t)
	t.Setenv("CONFIG", writeConfigFile(t, "di-key: key-from-file\n"))

	cfg, err := executeForConfig(t, "--di-key", "key", "--di-endpoint", "https://flag.example",
		"--beleg-manager-data-directory", dataDir)

	require.NoError(t, err)
	assert.Empty(t, cfg.ConfigFile, "CONFIG must not pretend a config file was used")
	assert.Equal(t, "key", cfg.DIKey)
}
