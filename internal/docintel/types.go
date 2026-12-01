package docintel

import "fmt"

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
	Status        string         `json:"status"`
	AnalyzeResult *AnalyzeResult `json:"analyzeResult"`
	Error         *apiError      `json:"error"`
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

// AnalyzeResult is the result of a completed analysis. AnalyzeResult and the types it contains model the
// fields of the REST API's JSON schema that Hermine reads, see
// https://learn.microsoft.com/en-us/rest/api/aiservices/document-models/get-analyze-result?view=rest-aiservices-v4.0%20(2024-11-30)
type AnalyzeResult struct {
	Documents []Document `json:"documents"`
}

// Document is one document found in an analyzed file, e.g. one invoice.
type Document struct {
	DocType string           `json:"docType"`
	Fields  map[string]Field `json:"fields"`
}

// Field is a field extracted from a document. Depending on the field's type one of the Value* fields is set.
type Field struct {
	Content       string       `json:"content"`
	Confidence    float64      `json:"confidence"`
	ValueDate     *string      `json:"valueDate,omitempty"`
	ValueCurrency *Currency    `json:"valueCurrency,omitempty"`
	ValueArray    *[]FieldItem `json:"valueArray,omitempty"`
}

// Currency is the value of a currency field.
type Currency struct {
	Amount float64 `json:"amount"`
}

// FieldItem is an element of an array field, e.g. one invoice item or one tax detail.
type FieldItem struct {
	ValueObject map[string]Field `json:"valueObject"`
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
