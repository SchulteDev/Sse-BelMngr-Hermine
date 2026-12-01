package docintel

import (
	"fmt"
	"time"
)

// DocTypeInvoice is the document type of documents the prebuilt-invoice model recognized as invoice.
const DocTypeInvoice = "invoice"

// Field names of the prebuilt-invoice model, see
// https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/prebuilt/invoice.
const (
	FieldInvoiceTotal = "InvoiceTotal"
	FieldVendorName   = "VendorName"
	FieldCustomerName = "CustomerName"
	FieldItems        = "Items"
	FieldDescription  = "Description"
	FieldInvoiceID    = "InvoiceId"
	FieldInvoiceDate  = "InvoiceDate"
	FieldTaxDetails   = "TaxDetails"
	FieldRate         = "Rate"
)

// Analyze operation states, see
// https://learn.microsoft.com/en-us/rest/api/aiservices/document-models/get-analyze-result?view=rest-aiservices-v4.0%20(2024-11-30)
const (
	statusNotStarted = "notStarted"
	statusRunning    = "running"
	statusSucceeded  = "succeeded"
	statusFailed     = "failed"
	statusCanceled   = "canceled"
)

// analysisStatus is the response of polling the Operation-Location of an analysis.
type analysisStatus struct {
	Status              string         `json:"status"`
	CreatedDateTime     time.Time      `json:"createdDateTime"`
	LastUpdatedDateTime time.Time      `json:"lastUpdatedDateTime"`
	AnalyzeResult       *AnalyzeResult `json:"analyzeResult"`
	Error               *apiError      `json:"error"`
}

// apiError is the error object of a Document Intelligence response, e.g. of a failed analysis.
type apiError struct {
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	InnerError *apiError `json:"innererror"`
}

// String describes the error including its inner errors.
func (e *apiError) String() string {
	if e == nil {
		return "no error details"
	}
	s := fmt.Sprintf("code %s: %s", e.Code, e.Message)
	if e.InnerError != nil {
		s += " (" + e.InnerError.String() + ")"
	}

	return s
}

// AnalyzeResult is the result of a completed analysis. AnalyzeResult and the types it contains mirror the
// JSON schema of the REST API, see
// https://learn.microsoft.com/en-us/rest/api/aiservices/document-models/get-analyze-result?view=rest-aiservices-v4.0%20(2024-11-30)
type AnalyzeResult struct {
	APIVersion      string           `json:"apiVersion"`
	ModelID         string           `json:"modelId"`
	StringIndexType string           `json:"stringIndexType"`
	Content         string           `json:"content"`
	ContentFormat   string           `json:"contentFormat"`
	Pages           []map[string]any `json:"pages"`
	Tables          []map[string]any `json:"tables"`
	Documents       []Document       `json:"documents"`
}

// Document is one document found in an analyzed file, e.g. one invoice.
type Document struct {
	DocType         string           `json:"docType"`
	BoundingRegions []BoundingRegion `json:"boundingRegions"`
	Fields          map[string]Field `json:"fields"`
	Confidence      float64          `json:"confidence"`
	Spans           []Span           `json:"spans"`
}

// BoundingRegion locates content on a page.
type BoundingRegion struct {
	PageNumber int       `json:"pageNumber"`
	Polygon    []float64 `json:"polygon"`
}

// Field is a field extracted from a document. Depending on Type one of the Value* fields is set.
type Field struct {
	Type            string           `json:"type"`
	Content         string           `json:"content"`
	BoundingRegions []BoundingRegion `json:"boundingRegions"`
	Confidence      float64          `json:"confidence"`
	Spans           []Span           `json:"spans"`
	// Specialized field values.
	ValueString   *string      `json:"valueString,omitempty"`
	ValueDate     *string      `json:"valueDate,omitempty"`
	ValueNumber   *float64     `json:"valueNumber,omitempty"`
	ValueCurrency *Currency    `json:"valueCurrency,omitempty"`
	ValueAddress  *Address     `json:"valueAddress,omitempty"`
	ValueArray    *[]FieldItem `json:"valueArray,omitempty"`
}

// Span locates content in AnalyzeResult.Content.
type Span struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
}

// Currency is the value of a currency field.
type Currency struct {
	CurrencySymbol string  `json:"currencySymbol"`
	Amount         float64 `json:"amount"`
	CurrencyCode   string  `json:"currencyCode"`
}

// Address is the value of an address field.
type Address struct {
	HouseNumber   string `json:"houseNumber"`
	Road          string `json:"road"`
	City          string `json:"city"`
	CountryRegion string `json:"countryRegion"`
	StreetAddress string `json:"streetAddress"`
}

// FieldItem is an element of an array field, e.g. one invoice item or one tax detail.
type FieldItem struct {
	Type            string           `json:"type"`
	ValueObject     map[string]Field `json:"valueObject"`
	Content         string           `json:"content"`
	BoundingRegions []BoundingRegion `json:"boundingRegions"`
	Confidence      float64          `json:"confidence"`
	Spans           []Span           `json:"spans"`
}

func (s *analysisStatus) isStatusInProgress() bool {
	return s.Status == statusRunning || s.Status == statusNotStarted
}

func (s *analysisStatus) isStatusSucceeded() bool {
	return s.Status == statusSucceeded
}

func (s *analysisStatus) isStatusFailedOrCanceled() bool {
	return s.Status == statusFailed || s.Status == statusCanceled
}
