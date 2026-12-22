package importer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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

// formulaStart also matches after separators within a cell: a spreadsheet may split the line at them.
var formulaStart = regexp.MustCompile(`(^|[;\t\r\n])([=+\-@])`)

// escapeFormulas keeps a spreadsheet from running text of an invoice as a formula.
func escapeFormulas(text string) string {
	return formulaStart.ReplaceAllString(text, "$1'$2")
}

func logFileName(t time.Time) string {
	return fmt.Sprintf("_import-log-%s.csv", t.Format(belegmanager.RunTimestampLayout))
}

func writeLogFile(dir string, t time.Time, results []importResult) (string, error) {
	logFilePath := filepath.Join(dir, logFileName(t))
	logFile, err := os.OpenFile(logFilePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("failed to create CSV log file: %w", err)
	}

	writeErr := writeLog(logFile, results)
	if err := errors.Join(writeErr, logFile.Close()); err != nil {
		return "", fmt.Errorf("failed to write CSV log file %s: %w", logFilePath, err)
	}

	return logFilePath, nil
}

func writeLog(w io.Writer, results []importResult) error {
	header := []string{"OriginalPath", "BelegID", "BelegName", "BelegDate", "InvoiceTotal", "InvoiceTotalConfidence", "VatRate", "Status", "Error"}
	rows := make([][]string, len(results))
	for i, result := range results {
		rows[i] = result.csvLogRow()
	}

	return csv.NewWriter(w).WriteAll(append([][]string{header}, rows...))
}

func (r importResult) csvLogRow() []string {
	belegColumns := belegToCsvLog(r.beleg)
	documentColumns := documentToCsvLog(r.document)

	errorMessage := ""
	if r.err != nil {
		errorMessage = escapeFormulas(r.err.Error())
	}

	return slices.Concat([]string{escapeFormulas(r.file)}, belegColumns, documentColumns, []string{r.status(), errorMessage})
}

func (r importResult) status() string {
	switch {
	case r.err != nil:
		return statusFailed
	case r.skipped:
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
		escapeFormulas(beleg.Name),
		stringOrEmpty(beleg.BelegDate),
		formatFloat(beleg.Amount),
	}
}

func documentToCsvLog(d *docintel.Document) []string {
	if d == nil {
		return []string{"", ""}
	}

	return []string{
		formatFloat(d.InvoiceTotalConfidence),
		formatFloat(d.VATRate),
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
