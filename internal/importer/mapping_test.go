package importer

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

func Test_comment(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]docintel.Field
		items          *[]docintel.Field
		expectedOutput string
	}{
		{
			name: "Single item with high confidence",
			documentFields: map[string]docintel.Field{
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Test item description"},
							},
						},
					},
				},
				docintel.FieldInvoiceTotal: {Confidence: 0.95},
			},
			expectedOutput: "- Test item description" + prefixInvoiceTotalConfidence + "0.95",
		},
		{
			name: "Multiple items with long description",
			documentFields: map[string]docintel.Field{
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "This description is longer than forty characters"},
							},
						},
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Another very long description of an item, product, or whatever"},
							},
						},
					},
				},
				docintel.FieldInvoiceTotal: {Confidence: 0.85},
			},
			expectedOutput: "- This description is longer than forty characters\n" +
				"- Another very long description of an item, product, or whatever" + prefixInvoiceTotalConfidence + "0.85",
		},
		{
			name: "Empty items array",
			documentFields: map[string]docintel.Field{
				docintel.FieldItems:        {ValueArray: &[]docintel.FieldItem{}},
				docintel.FieldInvoiceTotal: {Confidence: 1.0},
			},
			expectedOutput: prefixInvoiceTotalConfidence + "1.00",
		},
		{
			name: "Nil gross confidence",
			documentFields: map[string]docintel.Field{
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Item without confidence"},
							},
						},
					},
				},
			},
			expectedOutput: "- Item without confidence" + prefixInvoiceTotalConfidence + "-",
		},
		{
			name:           "Missing Items field",
			documentFields: map[string]docintel.Field{},
			expectedOutput: prefixInvoiceTotalConfidence + "-",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := docintel.Document{Fields: tt.documentFields}
			c := comment(&d)

			require.Equal(t, tt.expectedOutput, c)
		})
	}
}

func Test_invoiceName(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]docintel.Field
		expectedOutput string
	}{
		{
			name: "Single item with description",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName: {Content: "Vendor A"},
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{ValueObject: map[string]docintel.Field{docintel.FieldDescription: {Content: "Item with short description"}}},
					},
				},
			},
			expectedOutput: "Item with short description from Vendor A to ",
		},
		{
			name: "Single item with truncated description",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName: {Content: "Vendor B"},
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Very long description exceeding forty characters for truncation"},
							},
						},
					},
				},
			},
			expectedOutput: "Very long description exceeding forty... from Vendor B to ",
		},
		{
			name: "Single item with truncated German description containing multibyte runes",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName: {Content: "Hotel Garnì"},
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								// Byte slicing at 37 would cut the 'ö' of "Größe" in half.
								docintel.FieldDescription: {Content: "2x Übernachtung mit Frühstück, Größe Doppelzimmer, Münchner Straße"},
							},
						},
					},
				},
			},
			expectedOutput: "2x Übernachtung mit Frühstück, Größe ... from Hotel Garnì to ",
		},
		{
			name: "Multiple items",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor C"},
				docintel.FieldCustomerName: {Content: "Customer X"},
				docintel.FieldInvoiceID:    {Content: "INV12345"},
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "First item"},
							},
						},
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Second item"},
							},
						},
					},
				},
			},
			expectedOutput: "Invoice INV12345 from Vendor C to Customer X",
		},
		{
			name: "Missing VendorName field",
			documentFields: map[string]docintel.Field{
				docintel.FieldItems: {
					ValueArray: &[]docintel.FieldItem{
						{
							ValueObject: map[string]docintel.Field{
								docintel.FieldDescription: {Content: "Single item description"},
							},
						},
					},
				},
			},
			expectedOutput: "Single item description from  to ",
		},
		{
			name: "Empty Items array",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor D"},
				docintel.FieldCustomerName: {Content: "Customer Y"},
				docintel.FieldInvoiceID:    {Content: "INV67890"},
				docintel.FieldItems:        {ValueArray: &[]docintel.FieldItem{}},
			},
			expectedOutput: "Invoice INV67890 from Vendor D to Customer Y",
		},
		{
			name: "Nil Items array",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor E"},
				docintel.FieldCustomerName: {Content: "Customer Z"},
				docintel.FieldInvoiceID:    {Content: "INV99999"},
			},
			expectedOutput: "Invoice INV99999 from Vendor E to Customer Z",
		},
		{
			name: "Missing Items field",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor F"},
				docintel.FieldCustomerName: {Content: "Customer W"},
				docintel.FieldInvoiceID:    {Content: "INV00000"},
			},
			expectedOutput: "Invoice INV00000 from Vendor F to Customer W",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := docintel.Document{
				Fields: tt.documentFields,
			}
			invoiceName := invoiceName(&d)
			require.Equal(t, tt.expectedOutput, invoiceName)
			require.True(t, utf8.ValidString(invoiceName), "invoice name must be valid UTF-8")
		})
	}
}

func Test_truncateRunes(t *testing.T) {
	tests := []struct {
		input    string
		maxRunes int
		expected string
	}{
		{input: "", maxRunes: 40, expected: ""},
		{input: strings.Repeat("ä", 40), maxRunes: 40, expected: strings.Repeat("ä", 40)},
		{input: strings.Repeat("ä", 41), maxRunes: 40, expected: strings.Repeat("ä", 37) + "..."},
		{input: strings.Repeat("€", 100), maxRunes: 10, expected: strings.Repeat("€", 7) + "..."},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			truncated := truncateRunes(tt.input, tt.maxRunes)
			assert.Equal(t, tt.expected, truncated)
			assert.LessOrEqual(t, utf8.RuneCountInString(truncated), tt.maxRunes)
			assert.True(t, utf8.ValidString(truncated))
		})
	}
}

func Test_belegData_categories(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]docintel.Field
		want           []string
	}{
		{
			name: "customer, then vendor, comma separated",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor\nRoad 2"},
				docintel.FieldCustomerName: {Content: "Customer\nStreet 1\n"},
			},
			want: []string{"Customer, Street 1", "Vendor, Road 2"},
		},
		{
			name: "empty customer skipped",
			documentFields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor"},
				docintel.FieldCustomerName: {Content: "\n"},
			},
			want: []string{"Vendor"},
		},
		{
			name:           "none",
			documentFields: map[string]docintel.Field{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, belegData(&docintel.Document{Fields: tt.documentFields}).Categories)
		})
	}
}
