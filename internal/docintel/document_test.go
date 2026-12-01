package docintel

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodeDocument(t *testing.T, documentJSON string) Document {
	t.Helper()

	var d Document
	require.NoError(t, json.Unmarshal([]byte(documentJSON), &d))

	return d
}

func TestDocument_UnmarshalJSON_fixture(t *testing.T) {
	content, readErr := os.ReadFile(filepath.Join(testDataDirectoryName, "di_result.json"))
	require.NoError(t, readErr)
	var status analysisStatus
	require.NoError(t, json.Unmarshal(content, &status))

	require.Len(t, status.AnalyzeResult.Documents, 1)
	assert.Equal(t, Document{
		DocType:                DocTypeInvoice,
		VendorName:             "CONTOSO",
		CustomerName:           "MICROSOFT",
		InvoiceID:              "654123",
		InvoiceDate:            new("2023-01-15"),
		InvoiceTotal:           new(118368.0),
		InvoiceTotalConfidence: new(0.95),
		VATRate:                new(20.0),
		ItemDescriptions:       []string{"MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION\nVIDEO\nPO 99881234"},
	}, status.AnalyzeResult.Documents[0])
}

func TestDocument_UnmarshalJSON_texts(t *testing.T) {
	d := decodeDocument(t, `{"docType":"invoice","fields":{
		"VendorName":{"content":"Vendor\nRoad 2"},
		"CustomerName":{"content":"Customer\nStreet 1\n"},
		"InvoiceId":{"content":"INV-1"},
		"InvoiceDate":{"content":"15/01/2023","valueDate":"2023-01-15"}}}`)

	assert.Equal(t, Document{
		DocType:      DocTypeInvoice,
		VendorName:   "Vendor\nRoad 2",
		CustomerName: "Customer\nStreet 1\n",
		InvoiceID:    "INV-1",
		InvoiceDate:  new("2023-01-15"),
	}, d, "texts are kept as recognized, newlines included")
}

func TestDocument_UnmarshalJSON_missingFields(t *testing.T) {
	for _, documentJSON := range []string{`{}`, `{"fields":null}`, `{"fields":{}}`} {
		t.Run(documentJSON, func(t *testing.T) {
			assert.Equal(t, Document{}, decodeDocument(t, documentJSON))
		})
	}
}

func TestDocument_UnmarshalJSON_invalid(t *testing.T) {
	var d Document

	require.Error(t, json.Unmarshal([]byte(`{"fields":[]}`), &d))
}

func TestDocument_UnmarshalJSON_invoiceDate(t *testing.T) {
	assert.Nil(t, decodeDocument(t, `{"fields":{"InvoiceDate":{"content":"someday"}}}`).InvoiceDate,
		"a date not recognized as one has no value")
}

func TestDocument_UnmarshalJSON_invoiceTotal(t *testing.T) {
	tests := []struct {
		name               string
		fields             string
		expectedTotal      *float64
		expectedConfidence *float64
	}{
		{
			name:               "amount and confidence",
			fields:             `{"InvoiceTotal":{"confidence":0.85,"valueCurrency":{"amount":123.45}}}`,
			expectedTotal:      new(123.45),
			expectedConfidence: new(0.85),
		},
		{
			name:               "zero amount and zero confidence",
			fields:             `{"InvoiceTotal":{"confidence":0,"valueCurrency":{"amount":0}}}`,
			expectedTotal:      new(0.0),
			expectedConfidence: new(0.0),
		},
		{
			name:               "without currency value, the confidence remains",
			fields:             `{"InvoiceTotal":{"confidence":0.85,"content":"123,45"}}`,
			expectedConfidence: new(0.85),
		},
		{
			name:               "without confidence",
			fields:             `{"InvoiceTotal":{}}`,
			expectedConfidence: new(0.0),
		},
		{
			name:   "missing",
			fields: `{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := decodeDocument(t, `{"fields":`+tt.fields+`}`)

			assert.Equal(t, tt.expectedTotal, d.InvoiceTotal)
			assert.Equal(t, tt.expectedConfidence, d.InvoiceTotalConfidence)
		})
	}
}

func TestDocument_UnmarshalJSON_vatRate(t *testing.T) {
	tests := []struct {
		name        string
		taxDetails  string
		expectedVAT *float64
	}{
		{name: "one rate", taxDetails: `[{"valueObject":{"Rate":{"content":"10%"}}}]`, expectedVAT: new(10.0)},
		{name: "unparsable rate", taxDetails: `[{"valueObject":{"Rate":{"content":"Invalid%"}}}]`},
		{name: "without rate", taxDetails: `[{"valueObject":{"Amount":{"content":"1.90"}}}]`},
		{name: "several rates", taxDetails: `[{"valueObject":{"Rate":{"content":"10%"}}},{"valueObject":{"Rate":{"content":"20%"}}}]`},
		{name: "none", taxDetails: `[]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := decodeDocument(t, `{"fields":{"TaxDetails":{"valueArray":`+tt.taxDetails+`}}}`)

			assert.Equal(t, tt.expectedVAT, d.VATRate)
		})
	}

	t.Run("missing", func(t *testing.T) {
		assert.Nil(t, decodeDocument(t, `{"fields":{"TaxDetails":{}}}`).VATRate)
		assert.Nil(t, decodeDocument(t, `{"fields":{}}`).VATRate)
	})
}

func TestDocument_UnmarshalJSON_itemDescriptions(t *testing.T) {
	tests := []struct {
		name     string
		items    string
		expected []string
	}{
		{
			name: "in order, newlines included",
			items: `{"valueArray":[{"valueObject":{"Description":{"content":"First\nitem"}}},` +
				`{"valueObject":{"Description":{"content":"Second item"}}}]}`,
			expected: []string{"First\nitem", "Second item"},
		},
		{
			name:     "an item without description is kept as empty",
			items:    `{"valueArray":[{"valueObject":{"Amount":{"content":"1.00"}}},{"valueObject":{"Description":{"content":"Item"}}}]}`,
			expected: []string{"", "Item"},
		},
		{name: "empty", items: `{"valueArray":[]}`},
		{name: "without values", items: `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := decodeDocument(t, `{"fields":{"Items":`+tt.items+`}}`)

			assert.Equal(t, tt.expected, d.ItemDescriptions)
		})
	}
}

func TestDocument_IsInvoice(t *testing.T) {
	for documentJSON, expected := range map[string]bool{`{"docType":"invoice"}`: true, `{"docType":"receipt"}`: false, `{}`: false} {
		d := decodeDocument(t, documentJSON)
		assert.Equal(t, expected, d.IsInvoice(), documentJSON)
	}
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
		vat, err := parseVATRate(input)
		require.NoError(t, err, input)
		assert.InDelta(t, expected, vat, 0, input)
	}

	for _, invalid := range []string{"", "%", "Invalid%", "MwSt. 19%", " 19%"} {
		_, err := parseVATRate(invalid)
		require.Error(t, err, invalid)
	}
}

func FuzzParseVATRate(f *testing.F) {
	for _, seed := range []string{"19%", "19 %", "19,0%.", "7 %", ""} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, s string) {
		vat, err := parseVATRate(s)

		before, _, found := strings.Cut(s, "%")
		if !found {
			return
		}
		vatBefore, errBefore := parseVATRate(before)
		require.Equal(t, err == nil, errBefore == nil, "%q and %q must both parse or both fail", s, before)
		if err == nil {
			assert.Equal(t, math.Float64bits(vatBefore), math.Float64bits(vat), "%q and %q must parse to the same rate", s, before)
		}
	})
}
