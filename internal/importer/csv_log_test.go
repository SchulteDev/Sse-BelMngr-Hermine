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
		BelegDate: nil, // must not panic
		Amount:    new(12.34),
	}

	assert.NotPanics(t, func() {
		row := belegToCsvLog(beleg)
		assert.Equal(t, []string{"123", testBelegName, "", "12.34"}, row)
	})
}

func Test_importResult_csvLogRow(t *testing.T) {
	result := importResult{
		file: "C:/test.pdf",
		beleg: &belegmanager.Beleg{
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

func Test_writeLog(t *testing.T) {
	results := []importResult{
		{file: testFile, err: errors.New(`analysis failed: "quoted", with comma`)},
		{
			file:     "b.pdf",
			document: &docintel.Document{InvoiceTotalConfidence: new(0.951), VATRate: new(19.0)},
			beleg: &belegmanager.Beleg{
				ID:        7,
				Name:      "Invoice, with comma",
				BelegDate: new("2025-01-01"),
				Amount:    new(119.0),
			},
		},
		{file: "c.pdf", beleg: &belegmanager.Beleg{ID: 8, Name: "Imported before"}, skipped: true},
	}

	var buf bytes.Buffer
	require.NoError(t, writeLog(&buf, results))

	assert.Equal(t, "OriginalPath,BelegID,BelegName,BelegDate,InvoiceTotal,InvoiceTotalConfidence,VatRate,Status,Error\n"+
		`a.pdf,,,,,,,failed,"analysis failed: ""quoted"", with comma"`+"\n"+
		`b.pdf,7,"Invoice, with comma",2025-01-01,119.00,0.95,19.00,imported,`+"\n"+
		"c.pdf,8,Imported before,,,,,skipped,\n", buf.String())
}

func Test_writeLogFile(t *testing.T) {
	dir := t.TempDir()

	runAt := time.Date(2026, 12, 1, 9, 30, 0, 123456789, time.UTC)

	logFilePath, err := writeLogFile(dir, runAt, []importResult{{file: testFile}})

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "_import-log-20261201093000.123.csv"), logFilePath)
	content, readErr := os.ReadFile(logFilePath)
	require.NoError(t, readErr)
	assert.Contains(t, string(content), "a.pdf,,,,,,,imported,\n")

	_, err = writeLogFile(dir, runAt, nil)
	require.ErrorIs(t, err, os.ErrExist, "an existing log must not be overwritten")
	unchanged, readErr := os.ReadFile(logFilePath)
	require.NoError(t, readErr)
	assert.Equal(t, content, unchanged)
}

func Test_writeLogFile_missingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	logFilePath, err := writeLogFile(dir, time.Now(), []importResult{{file: testFile}})

	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorContains(t, err, "failed to create CSV log file")
	assert.Empty(t, logFilePath)
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func Test_writeLog_writeError(t *testing.T) {
	errDiskFull := errors.New("disk full")

	err := writeLog(writerFunc(func([]byte) (int, error) { return 0, errDiskFull }), []importResult{{file: testFile}})

	require.ErrorIs(t, err, errDiskFull)
}

func Test_escapeFormulas(t *testing.T) {
	tests := []struct{ text, want string }{
		{"", ""},
		{"Invoice 1 from Vendor", "Invoice 1 from Vendor"},
		{"a=b, c-d; e@f.example +1", "a=b, c-d; e@f.example +1"},
		{"=1+1", "'=1+1"},
		{"+1", "'+1"},
		{"-1", "'-1"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"\t=1", "\t'=1"},
		{"Invoice;=1+1;@x", "Invoice;'=1+1;'@x"},
		{"first\n=1\r\n-2", "first\n'=1\r\n'-2"},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			assert.Equal(t, tt.want, escapeFormulas(tt.text))
		})
	}
}

func Test_writeLog_escapesTextButNotNumbers(t *testing.T) {
	results := []importResult{{
		file:  "=a.pdf",
		beleg: &belegmanager.Beleg{ID: 1, Name: "=1+1 from Vendor", Amount: new(-12.0)},
		err:   errors.New("@failed"),
	}}

	var buf bytes.Buffer
	require.NoError(t, writeLog(&buf, results))

	assert.Contains(t, buf.String(), "\n'=a.pdf,1,'=1+1 from Vendor,,-12.00,,,failed,'@failed\n")
}
