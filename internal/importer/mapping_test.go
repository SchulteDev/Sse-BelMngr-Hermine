package importer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

func Test_belegData(t *testing.T) {
	tests := []struct {
		name     string
		document docintel.Document
		want     belegmanager.BelegData
	}{
		{
			name: "invoice with several items",
			document: docintel.Document{
				VendorName:             "Vendor\nRoad 2",
				CustomerName:           "Customer\nStreet 1\n",
				InvoiceID:              "INV-1",
				InvoiceDate:            new("2025-01-01"),
				InvoiceTotal:           new(119.0),
				InvoiceTotalConfidence: new(0.951),
				VATRate:                new(19.0),
				ItemDescriptions:       []string{"First\nitem", "Second item"},
			},
			want: belegmanager.BelegData{
				Name:       "Invoice INV-1 from Vendor Road 2 to Customer Street 1 ",
				Number:     "INV-1",
				Date:       new("2025-01-01"),
				Amount:     new(119.0),
				VAT:        new(19.0),
				Comment:    "- First item\n- Second item" + prefixInvoiceTotalConfidence + "0.95",
				Categories: []string{"Customer, Street 1", "Vendor, Road 2"},
			},
		},
		{
			name: "single item with confidence",
			document: docintel.Document{
				InvoiceTotalConfidence: new(0.95),
				ItemDescriptions:       []string{"Test item description"},
			},
			want: belegmanager.BelegData{
				Name:    "Test item description from  to ",
				Comment: "- Test item description" + prefixInvoiceTotalConfidence + "0.95",
			},
		},
		{
			name: "multiple items with long descriptions",
			document: docintel.Document{
				InvoiceTotalConfidence: new(0.85),
				ItemDescriptions: []string{
					"This description is longer than forty characters",
					"Another very long description of an item, product, or whatever",
				},
			},
			want: belegmanager.BelegData{
				Name: "Invoice  from  to ",
				Comment: "- This description is longer than forty characters\n" +
					"- Another very long description of an item, product, or whatever" + prefixInvoiceTotalConfidence + "0.85",
			},
		},
		{
			name: "no items with confidence",
			document: docintel.Document{
				InvoiceTotalConfidence: new(1.0),
				ItemDescriptions:       []string{},
			},
			want: belegmanager.BelegData{
				Name:    "Invoice  from  to ",
				Comment: prefixInvoiceTotalConfidence + "1.00",
			},
		},
		{
			name:     "single item without confidence",
			document: docintel.Document{ItemDescriptions: []string{"Item without confidence"}},
			want: belegmanager.BelegData{
				Name:    "Item without confidence from  to ",
				Comment: "- Item without confidence" + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name: "empty document",
			want: belegmanager.BelegData{
				Name:    "Invoice  from  to ",
				Comment: prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name: "single item with short description",
			document: docintel.Document{
				VendorName:       "Vendor A",
				ItemDescriptions: []string{"Item with short description"},
			},
			want: belegmanager.BelegData{
				Name:       "Item with short description from Vendor A to ",
				Comment:    "- Item with short description" + prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Vendor A"},
			},
		},
		{
			name: "single item with truncated description",
			document: docintel.Document{
				VendorName:       "Vendor B",
				ItemDescriptions: []string{"Very long description exceeding forty characters for truncation"},
			},
			want: belegmanager.BelegData{
				Name:       "Very long description exceeding forty... from Vendor B to ",
				Comment:    "- Very long description exceeding forty characters for truncation" + prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Vendor B"},
			},
		},
		{
			name: "single item with truncated German description containing multibyte runes",
			document: docintel.Document{
				VendorName: "Hotel Garnì",
				// Byte slicing at 37 would cut the 'ö' of "Größe" in half.
				ItemDescriptions: []string{"2x Übernachtung mit Frühstück, Größe Doppelzimmer, Münchner Straße"},
			},
			want: belegmanager.BelegData{
				Name:       "2x Übernachtung mit Frühstück, Größe ... from Hotel Garnì to ",
				Comment:    "- 2x Übernachtung mit Frühstück, Größe Doppelzimmer, Münchner Straße" + prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Hotel Garnì"},
			},
		},
		{
			name:     "single item with empty description",
			document: docintel.Document{ItemDescriptions: []string{""}},
			want: belegmanager.BelegData{
				Name:    " from  to ",
				Comment: "- " + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name:     "single item with description of exactly 40 runes",
			document: docintel.Document{ItemDescriptions: []string{strings.Repeat("ä", 40)}},
			want: belegmanager.BelegData{
				Name:    strings.Repeat("ä", 40) + " from  to ",
				Comment: "- " + strings.Repeat("ä", 40) + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name:     "single item with description of 41 runes",
			document: docintel.Document{ItemDescriptions: []string{strings.Repeat("ä", 41)}},
			want: belegmanager.BelegData{
				Name:    strings.Repeat("ä", 37) + "... from  to ",
				Comment: "- " + strings.Repeat("ä", 41) + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name:     "single item with description of 100 three-byte runes",
			document: docintel.Document{ItemDescriptions: []string{strings.Repeat("€", 100)}},
			want: belegmanager.BelegData{
				Name:    strings.Repeat("€", 37) + "... from  to ",
				Comment: "- " + strings.Repeat("€", 100) + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name: "multiple items",
			document: docintel.Document{
				VendorName:       "Vendor C",
				CustomerName:     "Customer X",
				InvoiceID:        "INV12345",
				ItemDescriptions: []string{"First item", "Second item"},
			},
			want: belegmanager.BelegData{
				Name:       "Invoice INV12345 from Vendor C to Customer X",
				Number:     "INV12345",
				Comment:    "- First item\n- Second item" + prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Customer X", "Vendor C"},
			},
		},
		{
			name:     "single item without vendor",
			document: docintel.Document{ItemDescriptions: []string{"Single item description"}},
			want: belegmanager.BelegData{
				Name:    "Single item description from  to ",
				Comment: "- Single item description" + prefixInvoiceTotalConfidence + "-",
			},
		},
		{
			name: "empty items",
			document: docintel.Document{
				VendorName:       "Vendor D",
				CustomerName:     "Customer Y",
				InvoiceID:        "INV67890",
				ItemDescriptions: []string{},
			},
			want: belegmanager.BelegData{
				Name:       "Invoice INV67890 from Vendor D to Customer Y",
				Number:     "INV67890",
				Comment:    prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Customer Y", "Vendor D"},
			},
		},
		{
			name: "no items",
			document: docintel.Document{
				VendorName:   "Vendor E",
				CustomerName: "Customer Z",
				InvoiceID:    "INV99999",
			},
			want: belegmanager.BelegData{
				Name:       "Invoice INV99999 from Vendor E to Customer Z",
				Number:     "INV99999",
				Comment:    prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Customer Z", "Vendor E"},
			},
		},
		{
			name: "empty customer skipped as category",
			document: docintel.Document{
				VendorName:   "Vendor",
				CustomerName: "\n",
			},
			want: belegmanager.BelegData{
				Name:       "Invoice  from Vendor to  ",
				Comment:    prefixInvoiceTotalConfidence + "-",
				Categories: []string{"Vendor"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, belegData(&tt.document))
		})
	}
}
