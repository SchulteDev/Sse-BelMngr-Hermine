package docintel

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	fieldInvoiceTotal = "InvoiceTotal"
	fieldVendorName   = "VendorName"
	fieldCustomerName = "CustomerName"
	fieldItems        = "Items"
	fieldDescription  = "Description"
	fieldInvoiceID    = "InvoiceId"
	fieldInvoiceDate  = "InvoiceDate"
	fieldTaxDetails   = "TaxDetails"
	fieldRate         = "Rate"
)

// Document is one of possibly several documents in an analyzed file. Its texts are the content as
// recognized, newlines included.
type Document struct {
	DocType      string
	VendorName   string
	CustomerName string
	InvoiceID    string
	// InvoiceDate is YYYY-MM-DD.
	InvoiceDate            *string
	InvoiceTotal           *float64
	InvoiceTotalConfidence *float64
	// VATRate is nil unless the document has exactly one tax detail with a parsable rate.
	VATRate          *float64
	ItemDescriptions []string
}

type rawDocument struct {
	DocType string           `json:"docType"`
	Fields  map[string]field `json:"fields"`
}

// field has one Value* set, depending on the field's type.
type field struct {
	Content       string           `json:"content"`
	Confidence    float64          `json:"confidence"`
	ValueDate     *string          `json:"valueDate"`
	ValueCurrency *currency        `json:"valueCurrency"`
	ValueArray    []field          `json:"valueArray"`
	ValueObject   map[string]field `json:"valueObject"`
}

type currency struct {
	Amount float64 `json:"amount"`
}

func (d *Document) UnmarshalJSON(data []byte) error {
	var raw rawDocument
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	fields := raw.Fields
	*d = Document{
		DocType:                raw.DocType,
		VendorName:             fields[fieldVendorName].Content,
		CustomerName:           fields[fieldCustomerName].Content,
		InvoiceID:              fields[fieldInvoiceID].Content,
		InvoiceDate:            fields[fieldInvoiceDate].ValueDate,
		InvoiceTotal:           invoiceTotal(fields),
		InvoiceTotalConfidence: invoiceTotalConfidence(fields),
		VATRate:                vatRate(fields[fieldTaxDetails]),
		ItemDescriptions:       itemDescriptions(fields[fieldItems]),
	}

	return nil
}

func (d *Document) IsInvoice() bool {
	return d.DocType == DocTypeInvoice
}

func invoiceTotal(fields map[string]field) *float64 {
	if total, exists := fields[fieldInvoiceTotal]; exists && total.ValueCurrency != nil {
		return &total.ValueCurrency.Amount
	}

	return nil
}

func invoiceTotalConfidence(fields map[string]field) *float64 {
	if total, exists := fields[fieldInvoiceTotal]; exists {
		return &total.Confidence
	}

	return nil
}

func vatRate(taxDetails field) *float64 {
	if len(taxDetails.ValueArray) != 1 {
		return nil
	}

	vat, err := parseVATRate(taxDetails.ValueArray[0].ValueObject[fieldRate].Content)
	if err != nil {
		return nil
	}

	return &vat
}

func itemDescriptions(items field) []string {
	if len(items.ValueArray) == 0 {
		return nil
	}

	descriptions := make([]string, len(items.ValueArray))
	for i, item := range items.ValueArray {
		descriptions[i] = item.ValueObject[fieldDescription].Content
	}

	return descriptions
}

// parseVATRate accepts rates as printed on invoices, e.g. "19%", "19 %" or "19,0%.".
func parseVATRate(s string) (float64, error) {
	vatAsString, _, _ := strings.Cut(s, "%")
	vatAsString = strings.TrimRight(vatAsString, " \t")
	vat, err := strconv.ParseFloat(strings.ReplaceAll(vatAsString, ",", "."), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid VAT rate %q: %w", s, err)
	}

	return vat, nil
}
