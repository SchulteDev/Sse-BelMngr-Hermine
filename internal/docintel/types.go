package docintel

import "fmt"

const DocTypeInvoice = "invoice"

// See https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/prebuilt/invoice.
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

const (
	statusNotStarted = "notStarted"
	statusRunning    = "running"
	statusSucceeded  = "succeeded"
	statusFailed     = "failed"
	statusCanceled   = "canceled"
)

type analysisStatus struct {
	Status        string         `json:"status"`
	AnalyzeResult *AnalyzeResult `json:"analyzeResult"`
	Error         *apiError      `json:"error"`
}

type apiError struct {
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	InnerError *apiError `json:"innererror"`
}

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

// AnalyzeResult and the types it contains model only the fields Hermine reads, see
// https://learn.microsoft.com/en-us/rest/api/aiservices/document-models/get-analyze-result?view=rest-aiservices-v4.0%20(2024-11-30)
type AnalyzeResult struct {
	Documents []Document `json:"documents"`
}

// Document is one of possibly several documents in an analyzed file.
type Document struct {
	DocType string           `json:"docType"`
	Fields  map[string]Field `json:"fields"`
}

// Field has one Value* set, depending on the field's type.
type Field struct {
	Content       string       `json:"content"`
	Confidence    float64      `json:"confidence"`
	ValueDate     *string      `json:"valueDate,omitempty"`
	ValueCurrency *Currency    `json:"valueCurrency,omitempty"`
	ValueArray    *[]FieldItem `json:"valueArray,omitempty"`
}

type Currency struct {
	Amount float64 `json:"amount"`
}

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
