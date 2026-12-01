package cli

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_logLevelDefaultIsString(t *testing.T) {
	assert.Equal(t, "info", viper.Get("log-level"))
}

func Test_bindFlags_returnsInvalidValueError(t *testing.T) {
	viper.SetEnvKeyReplacer(envKeyReplacer)
	viper.AutomaticEnv()
	t.Setenv("HERMINE_TEST_INT_FLAG", "not-a-number")
	t.Setenv("HERMINE_TEST_STRING_FLAG", "from-env")

	var intValue int
	var stringValue string
	cmd := &cobra.Command{}
	cmd.Flags().IntVar(&intValue, "hermine-test-int-flag", 1, "")
	cmd.Flags().StringVar(&stringValue, "hermine-test-string-flag", "default", "")

	err := bindFlags(cmd)

	require.ErrorContains(t, err, "hermine-test-int-flag")
	assert.Equal(t, 1, intValue)
	assert.Equal(t, "from-env", stringValue, "valid values are still applied")
}

func Test_initConfiguration_unreadableConfigFileIsError(t *testing.T) {
	previous := cmdConfigFile
	t.Cleanup(func() { cmdConfigFile = previous })
	cmdConfigFile = filepath.Join(t.TempDir(), "does-not-exist.yaml")

	err := initConfiguration()

	require.Error(t, err)
	assert.ErrorContains(t, err, "does-not-exist.yaml")
}

func Test_loadDotEnv_missingFileIsNoError(t *testing.T) {
	t.Chdir(t.TempDir())

	assert.NoError(t, loadDotEnv())
}
