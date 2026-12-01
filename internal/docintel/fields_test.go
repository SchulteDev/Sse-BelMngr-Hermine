package docintel

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fieldExampleField = "ExampleField"

func TestDocument_ContentCommaSeparated(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]Field
		fieldName      string
		expectedOutput string
	}{
		{
			name: "Single line content",
			documentFields: map[string]Field{
				fieldExampleField: {Content: "Single line data"},
			},
			fieldName:      fieldExampleField,
			expectedOutput: "Single line data",
		},
		{
			name: "Multiline content",
			documentFields: map[string]Field{
				fieldExampleField: {Content: "Line 1\nLine 2\nLine 3"},
			},
			fieldName:      fieldExampleField,
			expectedOutput: "Line 1, Line 2, Line 3",
		},
		{
			name: "Content with trailing newline",
			documentFields: map[string]Field{
				fieldExampleField: {Content: "Line 1\n"},
			},
			fieldName:      fieldExampleField,
			expectedOutput: "Line 1",
		},
		{
			name: "Empty content",
			documentFields: map[string]Field{
				fieldExampleField: {Content: ""},
			},
			fieldName:      fieldExampleField,
			expectedOutput: "",
		},
		{
			name: "Field not found",
			documentFields: map[string]Field{
				"AnotherField": {Content: "Sample data"},
			},
			fieldName:      "MissingField",
			expectedOutput: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diDoc := Document{Fields: tt.documentFields}
			require.Equal(t, tt.expectedOutput, diDoc.ContentCommaSeparated(tt.fieldName))
		})
	}
}

func TestDocument_InvoiceTotal(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]Field
		expectedGross  *float64
	}{
		{
			name: "Valid gross amount",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {ValueCurrency: &Currency{Amount: 123.45}},
			},
			expectedGross: new(123.45),
		},
		{
			name:           "Missing InvoiceTotal field",
			documentFields: map[string]Field{},
			expectedGross:  nil,
		},
		{
			name: "InvoiceTotal present with zero amount",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {ValueCurrency: &Currency{Amount: 0.0}},
			},
			expectedGross: new(0.0),
		},
		{
			name: "InvoiceTotal present with nil ValueCurrency",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {ValueCurrency: nil},
			},
			expectedGross: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diDoc := Document{Fields: tt.documentFields}
			require.Equal(t, tt.expectedGross, diDoc.InvoiceTotal())
		})
	}
}

func TestDocument_InvoiceTotalConfidence(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]Field
		expectedOutput *float64
	}{
		{
			name: "Field exists with confidence",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {Confidence: 0.85},
			},
			expectedOutput: new(0.85),
		},
		{
			name:           "Field missing",
			documentFields: map[string]Field{},
			expectedOutput: nil,
		},
		{
			name: "Field exists with zero confidence",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {Confidence: 0.0},
			},
			expectedOutput: new(0.0),
		},
		{
			name: "Confidence not set in field",
			documentFields: map[string]Field{
				FieldInvoiceTotal: {},
			},
			expectedOutput: new(0.0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diDoc := Document{Fields: tt.documentFields}
			require.Equal(t, tt.expectedOutput, diDoc.InvoiceTotalConfidence())
		})
	}
}

func TestDocument_VATRate(t *testing.T) {
	tests := []struct {
		name           string
		documentFields map[string]Field
		expectedVat    *float64
	}{
		{
			name: "Valid VAT field",
			documentFields: map[string]Field{
				FieldTaxDetails: {
					ValueArray: &[]FieldItem{
						{
							ValueObject: map[string]Field{
								FieldRate: {Content: "10%"},
							},
						},
					},
				},
			},
			expectedVat: new(10.0),
		},
		{
			name: "Invalid VAT field format",
			documentFields: map[string]Field{
				FieldTaxDetails: {
					ValueArray: &[]FieldItem{
						{
							ValueObject: map[string]Field{
								FieldRate: {Content: "Invalid%"},
							},
						},
					},
				},
			},
			expectedVat: nil,
		},
		{
			name: "Multiple TaxDetails entries",
			documentFields: map[string]Field{
				FieldTaxDetails: {
					ValueArray: &[]FieldItem{
						{
							ValueObject: map[string]Field{
								FieldRate: {Content: "10%"},
							},
						},
						{
							ValueObject: map[string]Field{
								FieldRate: {Content: "20%"},
							},
						},
					},
				},
			},
			expectedVat: nil,
		},
		{
			name:           "Missing TaxDetails field",
			documentFields: map[string]Field{},
			expectedVat:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diDoc := Document{Fields: tt.documentFields}
			require.Equal(t, tt.expectedVat, diDoc.VATRate())
		})
	}
}

func TestDocument_IsInvoice(t *testing.T) {
	diDoc := Document{DocType: DocTypeInvoice}
	require.True(t, diDoc.IsInvoice())
}

func TestDocument_IsInvoice_not(t *testing.T) {
	diDoc := Document{}
	require.False(t, diDoc.IsInvoice())
}

func TestParseVATRate(t *testing.T) {
	tests := map[string]float64{
		"19%":    19,
		"19 %":   19,
		"19,0%.": 19,
		"7 %":    7,
		"7,5%":   7.5,
		"16.0 %": 16,
		"0%":     0,
	}
	for input, expected := range tests {
		vat, err := ParseVATRate(input)
		require.NoError(t, err, input)
		assert.InDelta(t, expected, vat, 0, input)
	}

	for _, invalid := range []string{"", "%", "Invalid%", "MwSt. 19%", " 19%"} {
		_, err := ParseVATRate(invalid)
		require.Error(t, err, invalid)
	}
}

// FuzzParseVATRate checks that ParseVATRate never panics and ignores everything from the first percent sign on.
func FuzzParseVATRate(f *testing.F) {
	for _, seed := range []string{"19%", "19 %", "19,0%.", "7 %", ""} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, s string) {
		vat, err := ParseVATRate(s)

		before, _, found := strings.Cut(s, "%")
		if !found {
			return
		}
		vatBefore, errBefore := ParseVATRate(before)
		require.Equal(t, err == nil, errBefore == nil, "%q and %q must both parse or both fail", s, before)
		if err == nil {
			assert.Equal(t, math.Float64bits(vatBefore), math.Float64bits(vat), "%q and %q must parse to the same rate", s, before)
		}
	})
}
