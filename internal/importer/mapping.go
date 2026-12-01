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

// belegData maps an analyzed invoice to the values of its Beleg.
func belegData(d *docintel.Document) belegmanager.BelegData {
	return belegmanager.BelegData{
		Name:    invoiceName(d),
		Number:  d.Content(docintel.FieldInvoiceID),
		Date:    d.Fields[docintel.FieldInvoiceDate].ValueDate,
		Amount:  d.InvoiceTotal(),
		VAT:     d.VATRate(),
		Comment: comment(d),
	}
}

// comment lists the invoice items and the confidence of the invoice total.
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

// invoiceName is "<item> from <vendor> to <customer>" for invoices with exactly one item,
// otherwise "Invoice <id> from <vendor> to <customer>".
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

// truncateRunes shortens s to at most maxRunes runes, replacing the end by "..." if it is too long.
func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes-utf8.RuneCountInString(truncationSuffix)]) + truncationSuffix
}
