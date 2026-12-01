package docintel

import (
	"fmt"
	"strconv"
	"strings"
)

func (d *Document) IsInvoice() bool {
	return d.DocType == DocTypeInvoice
}

func (d *Document) Content(fieldName string) string {
	return d.Fields[fieldName].Content
}

func (d *Document) ContentCommaSeparated(fieldName string) string {
	commaContent := strings.ReplaceAll(d.Content(fieldName), "\n", ", ")

	return strings.TrimRight(commaContent, ", ")
}

func (d *Document) InvoiceTotal() *float64 {
	if field, exists := d.Fields[FieldInvoiceTotal]; exists && field.ValueCurrency != nil {
		return &field.ValueCurrency.Amount
	}

	return nil
}

func (d *Document) InvoiceTotalConfidence() *float64 {
	if field, exists := d.Fields[FieldInvoiceTotal]; exists {
		return &field.Confidence
	}

	return nil
}

// VATRate is nil unless the document has exactly one tax detail with a parsable rate.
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

// ParseVATRate accepts rates as printed on invoices, e.g. "19%", "19 %" or "19,0%.".
func ParseVATRate(s string) (float64, error) {
	vatAsString, _, _ := strings.Cut(s, "%")
	vatAsString = strings.TrimRight(vatAsString, " \t")
	vat, err := strconv.ParseFloat(strings.ReplaceAll(vatAsString, ",", "."), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid VAT rate %q: %w", s, err)
	}

	return vat, nil
}
