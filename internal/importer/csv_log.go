package importer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

// logFileTimestamp is the time format in the name of the CSV import log.
const logFileTimestamp = "20060102150405"

// Values of the Status column of the CSV import log.
const (
	statusImported = "imported"
	statusSkipped  = "skipped"
	statusFailed   = "failed"
)

// LogFileName returns the name of the CSV import log written at t, e.g. _import-log-20261201093000.csv.
func LogFileName(t time.Time) string {
	return fmt.Sprintf("_import-log-%s.csv", t.Format(logFileTimestamp))
}

// WriteLogFile writes the CSV import log of results into dir, named after t (see LogFileName), and returns its path.
func WriteLogFile(dir string, t time.Time, results []Result) (string, error) {
	logFilePath := filepath.Join(dir, LogFileName(t))
	logFile, err := os.Create(logFilePath)
	if err != nil {
		return "", fmt.Errorf("failed to create CSV log file: %w", err)
	}

	writeErr := WriteLog(logFile, results)
	if err := errors.Join(writeErr, logFile.Close()); err != nil {
		return "", fmt.Errorf("failed to write CSV log file %s: %w", logFilePath, err)
	}

	return logFilePath, nil
}

// WriteLog writes results as CSV with a header row to w. The Status column is imported, skipped (already imported
// unchanged) or failed; the Error column holds the error message of failed rows.
func WriteLog(w io.Writer, results []Result) error {
	csvWriter := csv.NewWriter(w)

	csvHeaders := []string{"OriginalPath", "BelegID", "BelegName", "BelegDate", docintel.FieldInvoiceTotal, "InvoiceTotalConfidence", "VatRate", "Status", "Error"}
	if err := csvWriter.Write(csvHeaders); err != nil {
		return err
	}
	for _, result := range results {
		if err := csvWriter.Write(result.csvLogRow()); err != nil {
			return err
		}
	}
	csvWriter.Flush()

	return csvWriter.Error()
}

func (r Result) csvLogRow() []string {
	belegColumns := belegToCsvLog(r.Beleg)
	documentColumns := documentToCsvLog(r.Document)

	errorMessage := ""
	if r.Err != nil {
		errorMessage = r.Err.Error()
	}

	row := make([]string, 0, 1+len(belegColumns)+len(documentColumns)+2) // + Status, Error
	row = append(row, r.File)
	row = append(row, belegColumns...)
	row = append(row, documentColumns...)
	row = append(row, r.status(), errorMessage)

	return row
}

// status returns the value of the Status column.
func (r Result) status() string {
	switch {
	case r.Err != nil:
		return statusFailed
	case r.Skipped:
		return statusSkipped
	default:
		return statusImported
	}
}

func belegToCsvLog(beleg *belegmanager.Beleg) []string {
	if beleg == nil {
		return []string{"", "", "", ""}
	}

	return []string{
		strconv.FormatUint(uint64(beleg.ID), 10),
		beleg.Name,
		stringOrEmpty(beleg.BelegDate),
		formatFloat(beleg.Amount),
	}
}

func documentToCsvLog(d *docintel.Document) []string {
	if d == nil {
		return []string{"", ""}
	}

	return []string{
		formatFloat(d.InvoiceTotalConfidence()),
		formatFloat(d.VATRate()),
	}
}

func formatFloat(value *float64) string {
	if value != nil {
		return fmt.Sprintf("%.2f", *value)
	}

	return ""
}

func stringOrEmpty(value *string) string {
	if value != nil {
		return *value
	}

	return ""
}
