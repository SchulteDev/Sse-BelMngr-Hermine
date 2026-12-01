package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const (
	docintelTestDataDir     = "../docintel/testdata"
	belegManagerTestDataDir = "../belegmanager/testdata"
	invoiceExampleFileName  = "Azure DI example english invoice.png"
)

// analyzerFunc adapts a function to Analyzer.
type analyzerFunc func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error)

func (f analyzerFunc) Analyze(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
	return f(ctx, filePath)
}

// fixtureAnalyzer returns the analysis of the example invoice for every file.
func fixtureAnalyzer(t *testing.T) analyzerFunc {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join(docintelTestDataDir, "di_result.json"))
	require.NoError(t, readErr)
	var status struct {
		AnalyzeResult *docintel.AnalyzeResult `json:"analyzeResult"`
	}
	require.NoError(t, json.Unmarshal(content, &status))

	return analyzerFunc(func(context.Context, string) (*docintel.AnalyzeResult, error) {
		return status.AnalyzeResult, nil
	})
}

// openBelegManagerStore copies the empty BelegManager database into a new data directory and opens it.
func openBelegManagerStore(t *testing.T) *belegmanager.Store {
	t.Helper()

	content, readErr := os.ReadFile(filepath.Join(belegManagerTestDataDir, "BelegManager_empty.db4"))
	require.NoError(t, readErr)
	dataDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, belegmanager.DatabaseFileName), content, 0o600))

	store, openErr := belegmanager.Open(t.Context(), dataDir)
	require.NoError(t, openErr)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	return store
}

// TestImporter_Run_belegManager imports the example invoice into the empty BelegManager database twice:
// the first run analyzes it and creates the Beleg, the second one skips it without analysis.
func TestImporter_Run_belegManager(t *testing.T) {
	store := openBelegManagerStore(t)
	invoiceFilePath := filepath.Join(docintelTestDataDir, invoiceExampleFileName)
	var analyzeCalls atomic.Int32
	analyzer := fixtureAnalyzer(t)
	countingFixtureAnalyzer := analyzerFunc(func(ctx context.Context, filePath string) (*docintel.AnalyzeResult, error) {
		analyzeCalls.Add(1)
		return analyzer(ctx, filePath)
	})
	im := New(countingFixtureAnalyzer, BelegManagerStore{Store: store}, 2)

	for run := range 2 {
		results := im.Run(t.Context(), []string{invoiceFilePath})

		require.Len(t, results, 1, "run %d", run)
		result := results[0]
		require.NoError(t, result.Err, "run %d", run)
		assert.Equal(t, invoiceFilePath, result.File)
		assert.Equal(t, run == 1, result.Skipped, "run %d", run)
		assert.Equal(t, run == 0, result.Document != nil, "run %d", run)
		assert.EqualValues(t, 1, analyzeCalls.Load(), "run %d: only the first run analyzes the file", run)
		beleg := result.Beleg
		require.NotNil(t, beleg)
		assert.EqualValues(t, 1, beleg.ID, "run %d must create or return the same Beleg", run)
		assert.Equal(t, "MICROSOFT AND CONTONSO PARTNERSHIP PR... from CONTOSO to MICROSOFT", beleg.Name)
		assert.Equal(t, "654123", *beleg.Number)
		assert.InEpsilon(t, 118368, *beleg.Amount, 0)
		assert.InEpsilon(t, 20.0, *beleg.VAT, 0)
		assert.Equal(t, "- MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION VIDEO PO 99881234"+prefixInvoiceTotalConfidence+"0.95", *beleg.Comment)
		assert.Equal(t, "2023-01-15", *beleg.BelegDate)
	}
	assert.FileExists(t, filepath.Join(store.DataDir(), invoiceExampleFileName))
}

func TestImporter_Run_boundedConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const concurrency = 2
		const fileCount = 6

		var inFlight, maxInFlight atomic.Int32
		analyzer := analyzerFunc(func(context.Context, string) (*docintel.AnalyzeResult, error) {
			current := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				observedMax := maxInFlight.Load()
				if current <= observedMax || maxInFlight.CompareAndSwap(observedMax, current) {
					break
				}
			}
			time.Sleep(time.Second) // virtual time within the synctest bubble
			return nil, errors.New("analysis failed")
		})

		filesToImport := make([]string, fileCount)
		for i := range filesToImport {
			filesToImport[i] = fmt.Sprintf("invoice-%d.pdf", i)
		}

		results := New(analyzer, &fakeStore{}, concurrency).Run(t.Context(), filesToImport)

		require.Len(t, results, fileCount, "one result per file must be collected")
		for i, result := range results {
			assert.Equal(t, filesToImport[i], result.File, "results keep the order of the files")
			assert.Nil(t, result.Beleg)
			require.EqualError(t, result.Err, "analysis failed")
		}
		assert.EqualValues(t, concurrency, maxInFlight.Load(), "at most %d documents may be analyzed concurrently", concurrency)
	})
}
