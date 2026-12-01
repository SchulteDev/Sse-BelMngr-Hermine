package docintel

import "fmt"

const DocTypeInvoice = "invoice"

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

// AnalyzeResult and the types it contains model only the fields Hermine reads.
type AnalyzeResult struct {
	Documents []Document `json:"documents"`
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
