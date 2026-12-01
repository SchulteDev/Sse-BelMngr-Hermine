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
		Number:     d.InvoiceID,
		Date:       d.InvoiceDate,
		Amount:     d.InvoiceTotal,
		VAT:        d.VATRate,
		Comment:    comment(d),
		Categories: categories(d),
	}
}

func categories(d *docintel.Document) []string {
	var names []string
	for _, content := range []string{d.CustomerName, d.VendorName} {
		if name := commaSeparated(content); name != "" {
			names = append(names, name)
		}
	}

	return names
}

func commaSeparated(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\n", ", "), ", ")
}

func oneLine(s string) string {
	return strings.ReplaceAll(s, "\n", " ")
}

func comment(d *docintel.Document) string {
	names := make([]string, len(d.ItemDescriptions))
	for n, description := range d.ItemDescriptions {
		names[n] = "- " + oneLine(description)
	}
	itemNamesTextBlock := strings.Join(names, "\n")

	confidenceText := "-"
	if grossConfidence := d.InvoiceTotalConfidence; grossConfidence != nil {
		confidenceText = fmt.Sprintf("%.2f", *grossConfidence)
	}

	return itemNamesTextBlock + prefixInvoiceTotalConfidence + confidenceText
}

func invoiceName(d *docintel.Document) string {
	vendorName := oneLine(d.VendorName)
	customerName := oneLine(d.CustomerName)

	if len(d.ItemDescriptions) == 1 {
		itemContent := truncateRunes(oneLine(d.ItemDescriptions[0]), maxInvoiceNameItemRunes)
		return fmt.Sprintf("%s from %s to %s", itemContent, vendorName, customerName)
	}

	return fmt.Sprintf("Invoice %s from %s to %s", d.InvoiceID, vendorName, customerName)
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes-utf8.RuneCountInString(truncationSuffix)]) + truncationSuffix
}
