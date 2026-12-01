package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

func Test_exitCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"import failures", fmt.Errorf("%w: 1 of 2 documents failed", errImportFailures), 2},
		{"other error", errors.New("database not accessible"), 1},
		{"interrupted", fmt.Errorf("import interrupted: %w", context.Canceled), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, exitCode(tt.err))
		})
	}
}

func Test_exitCode_ofRootCommand(t *testing.T) {
	dataDir := isolateEnvironment(t)
	cmd := newRootCommand(BuildInfo{}, func(context.Context, *cobra.Command, Config) error {
		return fmt.Errorf("%w: 1 of 1 documents failed", errImportFailures)
	})
	cmd.SetArgs([]string{"--di-key", "k", "--di-endpoint", "e", "--beleg-manager-data-directory", dataDir})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	assert.Equal(t, 2, exitCode(cmd.ExecuteContext(t.Context())))
}
