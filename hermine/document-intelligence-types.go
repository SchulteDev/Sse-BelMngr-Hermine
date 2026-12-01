package hermine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

const documentTypeInvoice = "invoice"

// Document Intelligence Field Names.
const (
	fieldInvoiceTotal = "InvoiceTotal"
	fieldVendorName   = "VendorName"
	fieldCustomerName = "CustomerName"
	fieldItems        = "Items"
	fieldDescription  = "Description"
	fieldInvoiceID    = "InvoiceId"
	fieldInvoiceDate  = "InvoiceDate"
	fieldTaxDetails   = "TaxDetails"
	fieldRate         = "Rate"
)

// Formatting constants for Document Intelligence output.
const (
	prefixInvoiceTotalConfidence = "\n\nInvoiceTotal confidence: "
	maxInvoiceNameItemRunes      = 40
	truncationSuffix             = "..."
)

// Document Intelligence analyze operation states, see
// https://learn.microsoft.com/en-us/rest/api/aiservices/document-models/get-analyze-result?view=rest-aiservices-v4.0%20(2024-11-30)
const (
	diStatusNotStarted = "notStarted"
	diStatusRunning    = "running"
	diStatusSucceeded  = "succeeded"
	diStatusFailed     = "failed"
	diStatusCanceled   = "canceled"
)

type diAnalysisStatus struct {
	Status              string           `json:"status"`
	CreatedDateTime     time.Time        `json:"createdDateTime"`
	LastUpdatedDateTime time.Time        `json:"lastUpdatedDateTime"`
	AnalyzeResult       *diAnalyzeResult `json:"analyzeResult"`
	Error               *diError         `json:"error"`
}

// diError is the error object of a Document Intelligence response, e.g. of a failed analysis.
type diError struct {
	Code       string   `json:"code"`
	Message    string   `json:"message"`
	InnerError *diError `json:"innererror"`
}

func (e *diError) String() string {
	if e == nil {
		return "no error details"
	}
	s := fmt.Sprintf("code %s: %s", e.Code, e.Message)
	if e.InnerError != nil {
		s += " (" + e.InnerError.String() + ")"
	}

	return s
}

type diAnalyzeResult struct {
	APIVersion      string           `json:"apiVersion"`
	ModelID         string           `json:"modelId"`
	StringIndexType string           `json:"stringIndexType"`
	Content         string           `json:"content"`
	ContentFormat   string           `json:"contentFormat"`
	Pages           []map[string]any `json:"pages"`
	Tables          []map[string]any `json:"tables"`
	Documents       []diDocument     `json:"documents"`
}

type diDocument struct {
	DocType         string                     `json:"docType"`
	BoundingRegions []diBoundingRegion         `json:"boundingRegions"`
	Fields          map[string]diDocumentField `json:"fields"`
	Confidence      float64                    `json:"confidence"`
	Spans           []diSpan                   `json:"spans"`
}

type diBoundingRegion struct {
	PageNumber int       `json:"pageNumber"`
	Polygon    []float64 `json:"polygon"`
}

type diDocumentField struct {
	Type            string             `json:"type"`
	Content         string             `json:"content"`
	BoundingRegions []diBoundingRegion `json:"boundingRegions"`
	Confidence      float64            `json:"confidence"`
	Spans           []diSpan           `json:"spans"`
	// Specialized field Fields.
	ValueString   *string                `json:"valueString,omitempty"`
	ValueDate     *string                `json:"valueDate,omitempty"`
	ValueNumber   *float64               `json:"valueNumber,omitempty"`
	ValueCurrency *diCurrency            `json:"valueCurrency,omitempty"`
	ValueAddress  *diAddress             `json:"valueAddress,omitempty"`
	ValueArray    *[]diDocumentFieldItem `json:"valueArray,omitempty"`
}

type diSpan struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
}

type diCurrency struct {
	CurrencySymbol string  `json:"currencySymbol"`
	Amount         float64 `json:"amount"`
	CurrencyCode   string  `json:"currencyCode"`
}

type diAddress struct {
	HouseNumber   string `json:"houseNumber"`
	Road          string `json:"road"`
	City          string `json:"city"`
	CountryRegion string `json:"countryRegion"`
	StreetAddress string `json:"streetAddress"`
}

type diDocumentFieldItem struct {
	Type            string                     `json:"type"`
	ValueObject     map[string]diDocumentField `json:"valueObject"`
	Content         string                     `json:"content"`
	BoundingRegions []diBoundingRegion         `json:"boundingRegions"`
	Confidence      float64                    `json:"confidence"`
	Spans           []diSpan                   `json:"spans"`
}

func (d *diAnalysisStatus) isStatusInProgress() bool {
	return d.Status == diStatusRunning || d.Status == diStatusNotStarted
}

func (d *diAnalysisStatus) isStatusSucceeded() bool {
	return d.Status == diStatusSucceeded
}

func (d *diAnalysisStatus) isStatusFailedOrCanceled() bool {
	return d.Status == diStatusFailed || d.Status == diStatusCanceled
}

func (d *diDocument) createComment() string {
	items := d.Fields[fieldItems].ValueArray
	itemNamesTextBlock := ""
	if items != nil {
		names := make([]string, len(*items))
		for n, item := range *items {
			itemDescription := item.ValueObject[fieldDescription].Content
			itemContent := strings.ReplaceAll(itemDescription, "\n", " ")
			names[n] = "- " + itemContent
		}
		itemNamesTextBlock = strings.Join(names, "\n")
	}

	confidenceText := "-"
	if grossConfidence := d.getGrossConfidence(); grossConfidence != nil {
		confidenceText = fmt.Sprintf("%.2f", *grossConfidence)
	}

	return fmt.Sprintf("%s"+prefixInvoiceTotalConfidence+"%s", itemNamesTextBlock, confidenceText)
}

func (d *diDocument) createInvoiceName() string {
	fields := d.Fields

	vendorName := fields[fieldVendorName].Content
	vendorName = strings.ReplaceAll(vendorName, "\n", " ")

	customerName := fields[fieldCustomerName].Content
	customerName = strings.ReplaceAll(customerName, "\n", " ")

	items := d.Fields[fieldItems].ValueArray
	if items != nil && len(*items) == 1 {
		item := (*items)[0]
		itemDescription := item.ValueObject[fieldDescription].Content
		itemContent := strings.ReplaceAll(itemDescription, "\n", " ")
		itemContent = truncateRunes(itemContent, maxInvoiceNameItemRunes)
		return fmt.Sprintf("%s from %s to %s", itemContent, vendorName, customerName)
	}

	return fmt.Sprintf("Invoice %s from %s to %s", fields[fieldInvoiceID].Content, vendorName, customerName)
}

// truncateRunes shortens s to at most maxRunes runes, replacing the end by "..." if it is too long.
func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes-utf8.RuneCountInString(truncationSuffix)]) + truncationSuffix
}

func (d *diDocument) getContentFieldCommaSeperated(fieldName string) string {
	rawContent := d.Fields[fieldName].Content
	commaContent := strings.ReplaceAll(rawContent, "\n", ", ")
	commaContent = strings.TrimRight(commaContent, ", ")

	return commaContent
}

func (d *diDocument) getGross() *float64 {
	fields := d.Fields
	if field, exists := fields[fieldInvoiceTotal]; exists && field.ValueCurrency != nil {
		return &field.ValueCurrency.Amount
	}

	log.Debug("Field 'InvoiceTotal' not found in document analysis for gross")
	return nil
}

func (d *diDocument) getGrossConfidence() *float64 {
	fields := d.Fields
	if field, exists := fields[fieldInvoiceTotal]; exists {
		return &field.Confidence
	}

	log.Debug("Field 'InvoiceTotal' not found in document analysis for gross confidence")
	return nil
}

func (d *diDocument) getVat() *float64 {
	taxDetails, taxDetailsExists := d.Fields[fieldTaxDetails]
	if !taxDetailsExists || taxDetails.ValueArray == nil {
		return nil
	}

	if len(*taxDetails.ValueArray) != 1 {
		log.Debugf("Not exact one but %d TaxDetails from analysis", len(*taxDetails.ValueArray))
		return nil
	}

	taxDetail := (*taxDetails.ValueArray)[0]
	taxRateObject := taxDetail.ValueObject[fieldRate]
	// vatAsStringWithPercentSign example: "19%", "19 %", "19,0%.".
	vatAsStringWithPercentSign := taxRateObject.Content
	vatAsString := vatAsStringWithPercentSign
	if percentIndex := strings.Index(vatAsString, "%"); percentIndex != -1 {
		vatAsString = vatAsString[:percentIndex]
	}
	vatAsString = strings.TrimRight(vatAsString, " \t")
	vatAsStringNormalized := strings.ReplaceAll(vatAsString, ",", ".")
	vat, err := strconv.ParseFloat(vatAsStringNormalized, 64)
	if err != nil {
		log.WithError(err).Debugf("%v", vatAsStringWithPercentSign)
		return nil
	}

	return &vat
}

func (d *diDocument) isTypeInvoice() bool {
	return d.DocType == documentTypeInvoice
}
