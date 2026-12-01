package importer

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const (
	prefixInvoiceTotalConfidence = "\n\nInvoiceTotal confidence: "
	maxInvoiceNameItemRunes      = 40
	truncationSuffix             = "..."
)

func belegData(d *docintel.Document) belegmanager.BelegData {
	return belegmanager.BelegData{
		Name:       invoiceName(d),
		Number:     d.Content(docintel.FieldInvoiceID),
		Date:       d.Fields[docintel.FieldInvoiceDate].ValueDate,
		Amount:     d.InvoiceTotal(),
		VAT:        d.VATRate(),
		Comment:    comment(d),
		Categories: categories(d),
	}
}

func categories(d *docintel.Document) []string {
	var names []string
	for _, field := range []string{docintel.FieldCustomerName, docintel.FieldVendorName} {
		if name := d.ContentCommaSeparated(field); name != "" {
			names = append(names, name)
		}
	}

	return names
}

func comment(d *docintel.Document) string {
	items := d.Fields[docintel.FieldItems].ValueArray
	itemNamesTextBlock := ""
	if items != nil {
		names := make([]string, len(*items))
		for n, item := range *items {
			itemDescription := item.ValueObject[docintel.FieldDescription].Content
			names[n] = "- " + strings.ReplaceAll(itemDescription, "\n", " ")
		}
		itemNamesTextBlock = strings.Join(names, "\n")
	}

	confidenceText := "-"
	if grossConfidence := d.InvoiceTotalConfidence(); grossConfidence != nil {
		confidenceText = fmt.Sprintf("%.2f", *grossConfidence)
	}

	return itemNamesTextBlock + prefixInvoiceTotalConfidence + confidenceText
}

func invoiceName(d *docintel.Document) string {
	vendorName := strings.ReplaceAll(d.Content(docintel.FieldVendorName), "\n", " ")
	customerName := strings.ReplaceAll(d.Content(docintel.FieldCustomerName), "\n", " ")

	items := d.Fields[docintel.FieldItems].ValueArray
	if items != nil && len(*items) == 1 {
		itemDescription := (*items)[0].ValueObject[docintel.FieldDescription].Content
		itemContent := truncateRunes(strings.ReplaceAll(itemDescription, "\n", " "), maxInvoiceNameItemRunes)
		return fmt.Sprintf("%s from %s to %s", itemContent, vendorName, customerName)
	}

	return fmt.Sprintf("Invoice %s from %s to %s", d.Content(docintel.FieldInvoiceID), vendorName, customerName)
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes-utf8.RuneCountInString(truncationSuffix)]) + truncationSuffix
}
