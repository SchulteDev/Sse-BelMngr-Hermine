package importer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const (
	statusImported = "imported"
	statusSkipped  = "skipped"
	statusFailed   = "failed"
)

func LogFileName(t time.Time) string {
	return fmt.Sprintf("_import-log-%s.csv", t.Format(belegmanager.RunTimestampLayout))
}

func WriteLogFile(dir string, t time.Time, results []Result) (string, error) {
	logFilePath := filepath.Join(dir, LogFileName(t))
	logFile, err := os.OpenFile(logFilePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("failed to create CSV log file: %w", err)
	}

	writeErr := WriteLog(logFile, results)
	if err := errors.Join(writeErr, logFile.Close()); err != nil {
		return "", fmt.Errorf("failed to write CSV log file %s: %w", logFilePath, err)
	}

	return logFilePath, nil
}

func WriteLog(w io.Writer, results []Result) error {
	header := []string{"OriginalPath", "BelegID", "BelegName", "BelegDate", docintel.FieldInvoiceTotal, "InvoiceTotalConfidence", "VatRate", "Status", "Error"}
	rows := make([][]string, len(results))
	for i, result := range results {
		rows[i] = result.csvLogRow()
	}

	return csv.NewWriter(w).WriteAll(append([][]string{header}, rows...))
}

func (r Result) csvLogRow() []string {
	belegColumns := belegToCsvLog(r.Beleg)
	documentColumns := documentToCsvLog(r.Document)

	errorMessage := ""
	if r.Err != nil {
		errorMessage = r.Err.Error()
	}

	return slices.Concat([]string{r.File}, belegColumns, documentColumns, []string{r.status(), errorMessage})
}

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
