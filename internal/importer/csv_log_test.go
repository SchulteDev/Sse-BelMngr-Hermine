package importer

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const testBelegName = "Test Beleg"

func TestBelegToCsvLog_NilBelegDate(t *testing.T) {
	beleg := &belegmanager.Beleg{
		ID:        123,
		Name:      testBelegName,
		BelegDate: nil, // This should trigger the panic if not handled.
		Amount:    new(12.34),
	}

	assert.NotPanics(t, func() {
		row := belegToCsvLog(beleg)
		assert.Equal(t, []string{"123", testBelegName, "", "12.34"}, row)
	})
}

func TestResult_csvLogRow(t *testing.T) {
	result := Result{
		File: "C:/test.pdf",
		Beleg: &belegmanager.Beleg{
			ID:        123,
			Name:      testBelegName,
			BelegDate: new("2025-01-01"),
			Amount:    new(12.34),
		},
	}

	row := result.csvLogRow()
	require.Len(t, row, 9)
	assert.Equal(t, "C:/test.pdf", row[0])
	assert.Equal(t, "123", row[1])
	assert.Equal(t, testBelegName, row[2])
	assert.Equal(t, "2025-01-01", row[3])
	assert.Equal(t, "12.34", row[4])
	assert.Empty(t, row[5])
	assert.Empty(t, row[6])
	assert.Equal(t, "imported", row[7])
	assert.Empty(t, row[8])
}

func TestResult_status(t *testing.T) {
	assert.Equal(t, "imported", Result{}.status())
	assert.Equal(t, "skipped", Result{Skipped: true}.status())
	assert.Equal(t, "failed", Result{Err: errors.New("x")}.status())
}

func TestWriteLog(t *testing.T) {
	results := []Result{
		{File: testFile, Err: errors.New(`analysis failed: "quoted", with comma`)},
		{
			File: "b.pdf",
			Document: &docintel.Document{Fields: map[string]docintel.Field{
				docintel.FieldInvoiceTotal: {Confidence: 0.951},
				docintel.FieldTaxDetails: {ValueArray: &[]docintel.FieldItem{
					{ValueObject: map[string]docintel.Field{docintel.FieldRate: {Content: "19 %"}}},
				}},
			}},
			Beleg: &belegmanager.Beleg{
				ID:        7,
				Name:      "Invoice, with comma",
				BelegDate: new("2025-01-01"),
				Amount:    new(119.0),
			},
		},
		{File: "c.pdf", Beleg: &belegmanager.Beleg{ID: 8, Name: "Imported before"}, Skipped: true},
	}

	var buf bytes.Buffer
	require.NoError(t, WriteLog(&buf, results))

	assert.Equal(t, "OriginalPath,BelegID,BelegName,BelegDate,InvoiceTotal,InvoiceTotalConfidence,VatRate,Status,Error\n"+
		`a.pdf,,,,,,,failed,"analysis failed: ""quoted"", with comma"`+"\n"+
		`b.pdf,7,"Invoice, with comma",2025-01-01,119.00,0.95,19.00,imported,`+"\n"+
		"c.pdf,8,Imported before,,,,,skipped,\n", buf.String())
}

func TestWriteLogFile(t *testing.T) {
	dir := t.TempDir()

	runAt := time.Date(2026, 12, 1, 9, 30, 0, 123456789, time.UTC)

	logFilePath, err := WriteLogFile(dir, runAt, []Result{{File: testFile}})

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "_import-log-20261201093000.123.csv"), logFilePath)
	content, readErr := os.ReadFile(logFilePath)
	require.NoError(t, readErr)
	assert.Contains(t, string(content), "a.pdf,,,,,,,imported,\n")

	_, err = WriteLogFile(dir, runAt, nil)
	require.ErrorIs(t, err, os.ErrExist, "an existing log must not be overwritten")
	unchanged, readErr := os.ReadFile(logFilePath)
	require.NoError(t, readErr)
	assert.Equal(t, content, unchanged)
}

func TestWriteLogFile_missingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	logFilePath, err := WriteLogFile(dir, time.Now(), []Result{{File: testFile}})

	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "failed to create CSV log file")
	assert.Empty(t, logFilePath)
}

// writerFunc adapts a function to io.Writer.
type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestWriteLog_writeError(t *testing.T) {
	errDiskFull := errors.New("disk full")

	err := WriteLog(writerFunc(func([]byte) (int, error) { return 0, errDiskFull }), []Result{{File: testFile}})

	require.ErrorIs(t, err, errDiskFull)
}
