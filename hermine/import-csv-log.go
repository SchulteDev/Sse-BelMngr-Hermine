package hermine

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

type processingDoneData struct {
	pathOfFileToImport string
	beleg              *bmDocBeleg
	doc                *diDocument
}

func (pdd processingDoneData) toCsvLogRow() []string {
	belegAsCsvLog := belegToCsvLog(pdd.beleg)
	docAsCsvLog := diDocumentToCsvLog(pdd.doc)

	logRow := make([]string, 0, 1+len(belegAsCsvLog)+len(docAsCsvLog))
	logRow = append(logRow, pdd.pathOfFileToImport)
	logRow = append(logRow, belegAsCsvLog...)
	logRow = append(logRow, docAsCsvLog...)

	return logRow
}

func logToCsv(ctx context.Context, belegManagerDirectory *os.File, pdds []*processingDoneData) (err error) {
	csvLogFileName := fmt.Sprintf("_import-log-%s.csv", now().Format(flatDateTime))
	csvLogFilePath := filepath.Join(belegManagerDirectory.Name(), csvLogFileName)
	csvLogFile, err := os.Create(csvLogFilePath)
	if err != nil {
		return fmt.Errorf("failed to create CSV log file: %w", err)
	}
	defer func() { err = errors.Join(err, csvLogFile.Close()) }()

	if err := writeToCsvLog(csvLogFile, pdds); err != nil {
		return fmt.Errorf("failed to write CSV log file %s: %w", csvLogFilePath, err)
	}
	logctx.From(ctx).InfoContext(ctx, "Wrote CSV log file", slog.String("csv_log_file", csvLogFilePath))

	return nil
}

func writeToCsvLog(w io.Writer, pdds []*processingDoneData) error {
	csvLogFileWriter := csv.NewWriter(w)

	csvHeaders := []string{"OriginalPath", "BelegID", "BelegName", "BelegDate", fieldInvoiceTotal, "InvoiceTotalConfidence", "VatRate"}
	if err := csvLogFileWriter.Write(csvHeaders); err != nil {
		return err
	}
	for _, pdd := range pdds {
		if err := csvLogFileWriter.Write(pdd.toCsvLogRow()); err != nil {
			return err
		}
	}
	csvLogFileWriter.Flush()

	return csvLogFileWriter.Error()
}

func belegToCsvLog(beleg *bmDocBeleg) []string {
	if beleg == nil {
		return []string{"", "", "", ""}
	}

	return []string{
		strconv.FormatUint(uint64(beleg.ID), 10),
		beleg.Name,
		convertStringPointerToString(beleg.BelegDate),
		convertFloatPointerToString(beleg.Amount),
	}
}

func diDocumentToCsvLog(d *diDocument) []string {
	if d == nil {
		return []string{"", ""}
	}

	return []string{
		convertFloatPointerToString(d.getGrossConfidence()),
		convertFloatPointerToString(d.getVat()),
	}
}

func convertFloatPointerToString(value *float64) string {
	if value != nil {
		return fmt.Sprintf("%.2f", *value)
	}

	return ""
}

func convertStringPointerToString(value *string) string {
	if value != nil {
		return *value
	}

	return ""
}
