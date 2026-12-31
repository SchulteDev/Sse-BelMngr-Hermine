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
	vendor, customer := partyName(d.VendorName), partyName(d.CustomerName)

	return belegmanager.BelegData{
		Name:       invoiceName(d, vendor, customer),
		Number:     d.InvoiceID,
		Date:       d.InvoiceDate,
		Amount:     d.InvoiceTotal,
		VAT:        d.VATRate,
		Comment:    comment(d),
		Categories: categories(customer, vendor),
	}
}

func categories(customer, vendor string) []string {
	var names []string
	for _, name := range []string{customer, vendor} {
		if name != "" {
			names = append(names, name)
		}
	}

	return names
}

func partyName(s string) string {
	var lines []string
	for line := range strings.Lines(s) {
		if text := strings.TrimSpace(line); text != "" {
			lines = append(lines, text)
		}
	}

	return strings.TrimRight(strings.Join(lines, ", "), ", ")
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

func invoiceName(d *docintel.Document, vendor, customer string) string {
	name := strings.TrimSpace("Invoice " + d.InvoiceID)
	if len(d.ItemDescriptions) == 1 {
		if item := strings.TrimSpace(oneLine(d.ItemDescriptions[0])); item != "" {
			name = truncateRunes(item, maxInvoiceNameItemRunes)
		}
	}
	if vendor != "" {
		name += " from " + vendor
	}
	if customer != "" {
		name += " to " + customer
	}

	return name
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes-utf8.RuneCountInString(truncationSuffix)]) + truncationSuffix
}
