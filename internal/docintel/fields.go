package docintel

import (
	"fmt"
	"strconv"
	"strings"
)

// IsInvoice reports whether the model classified the document as invoice.
func (d *Document) IsInvoice() bool {
	return d.DocType == DocTypeInvoice
}

// Content returns the content of the field fieldName, or "" if the document has no such field.
func (d *Document) Content(fieldName string) string {
	return d.Fields[fieldName].Content
}

// ContentCommaSeparated returns the content of the field fieldName with line breaks replaced by ", ",
// e.g. "CONTOSO LTD.\n123 Other St." becomes "CONTOSO LTD., 123 Other St.".
func (d *Document) ContentCommaSeparated(fieldName string) string {
	commaContent := strings.ReplaceAll(d.Content(fieldName), "\n", ", ")

	return strings.TrimRight(commaContent, ", ")
}

// InvoiceTotal returns the amount of the InvoiceTotal field, or nil if it is missing.
func (d *Document) InvoiceTotal() *float64 {
	if field, exists := d.Fields[FieldInvoiceTotal]; exists && field.ValueCurrency != nil {
		return &field.ValueCurrency.Amount
	}

	return nil
}

// InvoiceTotalConfidence returns the confidence of the InvoiceTotal field, or nil if it is missing.
func (d *Document) InvoiceTotalConfidence() *float64 {
	if field, exists := d.Fields[FieldInvoiceTotal]; exists {
		return &field.Confidence
	}

	return nil
}

// VATRate returns the VAT rate in percent if the document has exactly one tax detail with a parsable rate,
// otherwise nil.
func (d *Document) VATRate() *float64 {
	taxDetails, exists := d.Fields[FieldTaxDetails]
	if !exists || taxDetails.ValueArray == nil || len(*taxDetails.ValueArray) != 1 {
		return nil
	}

	taxDetail := (*taxDetails.ValueArray)[0]
	vat, err := ParseVATRate(taxDetail.ValueObject[FieldRate].Content)
	if err != nil {
		return nil
	}

	return &vat
}

// ParseVATRate parses a VAT rate as printed on invoices, e.g. "19%", "19 %" or "19,0%.", into percent.
// Everything from the first percent sign on is ignored, a decimal comma is accepted.
func ParseVATRate(s string) (float64, error) {
	vatAsString, _, _ := strings.Cut(s, "%")
	vatAsString = strings.TrimRight(vatAsString, " \t")
	vat, err := strconv.ParseFloat(strings.ReplaceAll(vatAsString, ",", "."), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid VAT rate %q: %w", s, err)
	}

	return vat, nil
}
