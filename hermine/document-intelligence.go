package hermine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	// diModelID See https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/model-overview for a list of all models.
	diModelID = "prebuilt-invoice"

	diAPIVersion = "2024-11-30"

	diDefaultPollInterval   = 1 * time.Second
	diDefaultMaxBackoff     = 30 * time.Second
	diHTTPRequestTimeout    = 30 * time.Second
	diMaxErrorBodyBytes     = 1024
	diJitterFractionDivisor = 5 // jitter adds up to 1/5 (20 %) of a delay
)

var (
	// errDIAnalysisFailed is returned when Document Intelligence reports the analysis as failed or canceled.
	errDIAnalysisFailed = errors.New("document analysis failed")
	// errDIUnexpectedResponse is returned for responses that neither indicate success nor a retryable condition.
	errDIUnexpectedResponse = errors.New("unexpected Document Intelligence response")
)

// diHTTPError is returned for non-retryable HTTP error statuses, e.g. 400, 401, 403 or 404.
type diHTTPError struct {
	statusCode int
	body       string
}

func (e *diHTTPError) Error() string {
	return fmt.Sprintf("Document Intelligence request failed with HTTP status %d: %s", e.statusCode, e.body)
}

// diClient talks to the Azure AI Document Intelligence REST API.
type diClient struct {
	hc       *http.Client
	endpoint string
	key      string
	// timeout is the overall deadline for analyzing one document; <= 0 means no deadline.
	timeout time.Duration
	// pollInterval is the delay between status polls and the base delay of the retry backoff.
	pollInterval time.Duration
	// maxBackoff caps the exponential retry backoff (not a server provided Retry-After).
	maxBackoff time.Duration
	// sleep waits for d or until ctx is done; replaceable in tests.
	sleep func(ctx context.Context, d time.Duration) error
}

func newDIClient(cfg DIConfig) *diClient {
	return &diClient{
		hc:           &http.Client{Timeout: diHTTPRequestTimeout},
		endpoint:     strings.TrimRight(cfg.Endpoint, "/"),
		key:          cfg.Key,
		timeout:      cfg.Timeout,
		pollInterval: diDefaultPollInterval,
		maxBackoff:   diDefaultMaxBackoff,
		sleep:        sleepContext,
	}
}

// diResponse is a fully read HTTP response.
type diResponse struct {
	statusCode int
	header     http.Header
	body       []byte
}

func (c *diClient) enqueueAnalysisAndWaitForCompletion(ctx context.Context, pathOfFileToImport string) (*diAnalyzeResult, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	result, err := c.analyze(ctx, pathOfFileToImport)
	if err != nil && errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("document analysis did not complete within %s: %w", c.timeout, err)
	}

	return result, err
}

func (c *diClient) analyze(ctx context.Context, pathOfFileToImport string) (*diAnalyzeResult, error) {
	runningAnalysisURL, enqueueErr := c.enqueueAnalysis(ctx, pathOfFileToImport)
	if enqueueErr != nil {
		return nil, enqueueErr
	}

	pollResult, pollErr := c.pollUntilCompletion(ctx, runningAnalysisURL)
	if pollErr != nil {
		return nil, pollErr
	}
	if pollResult.AnalyzeResult == nil {
		return nil, fmt.Errorf("%w: analyzeResult is missing", errDIUnexpectedResponse)
	}
	logctx.From(ctx).DebugContext(ctx, "Analysis done", slog.Int("documents", len(pollResult.AnalyzeResult.Documents)))

	return pollResult.AnalyzeResult, nil
}

func (c *diClient) enqueueAnalysis(ctx context.Context, pathOfFileToImport string) (*url.URL, error) {
	fileContent, readFileErr := os.ReadFile(pathOfFileToImport)
	if readFileErr != nil {
		return nil, fmt.Errorf("failed to read file to analyze: %w", readFileErr)
	}

	diURL := fmt.Sprintf("%s/documentintelligence/documentModels/%s:analyze?api-version=%s", c.endpoint, diModelID, diAPIVersion)
	newRequest := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, diURL, bytes.NewReader(fileContent))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		return req, nil
	}

	logctx.From(ctx).Log(ctx, logctx.LevelTrace, "Submitting file for analysis")
	resp, err := c.doWithRetry(ctx, newRequest)
	if err != nil {
		return nil, err
	}
	if resp.statusCode != http.StatusAccepted {
		return nil, fmt.Errorf("%w: analyze request returned HTTP status %d: %s", errDIUnexpectedResponse, resp.statusCode, truncateBody(resp.body))
	}

	operationLocation := resp.header.Get("Operation-Location")
	logctx.From(ctx).DebugContext(ctx, "Analysis submitted", slog.String("operation_location", operationLocation))
	if operationLocation == "" {
		return nil, fmt.Errorf("%w: Operation-Location header missing", errDIUnexpectedResponse)
	}

	operationURL, parseErr := url.Parse(operationLocation)
	if parseErr != nil {
		return nil, fmt.Errorf("%w: invalid Operation-Location header: %w", errDIUnexpectedResponse, parseErr)
	}

	return operationURL, nil
}

func (c *diClient) pollUntilCompletion(ctx context.Context, pollingURL *url.URL) (*diAnalysisStatus, error) {
	newRequest := func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, pollingURL.String(), nil)
	}

	for {
		resp, err := c.doWithRetry(ctx, newRequest)
		if err != nil {
			return nil, err
		}
		analysisStatus, done, evalErr := evaluatePollResponse(ctx, resp)
		if done || evalErr != nil {
			return analysisStatus, evalErr
		}

		delay := c.pollInterval
		if retryAfter, ok := parseRetryAfter(resp.header); ok {
			delay = retryAfter
		}
		if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
			return nil, sleepErr
		}
	}
}

// evaluatePollResponse returns done=true with the status once the analysis succeeded, or an error if it failed,
// was canceled or the response is unexpected. done=false means the analysis is still in progress.
func evaluatePollResponse(ctx context.Context, resp *diResponse) (*diAnalysisStatus, bool, error) {
	if resp.statusCode != http.StatusOK {
		return nil, false, fmt.Errorf("%w: polling returned HTTP status %d: %s", errDIUnexpectedResponse, resp.statusCode, truncateBody(resp.body))
	}

	var analysisStatus diAnalysisStatus
	if unmarshalErr := json.Unmarshal(resp.body, &analysisStatus); unmarshalErr != nil {
		return nil, false, fmt.Errorf("%w: failed to parse polling response: %w", errDIUnexpectedResponse, unmarshalErr)
	}

	logger := logctx.From(ctx)
	switch {
	case analysisStatus.isStatusSucceeded():
		logger.DebugContext(ctx, "Analysis succeeded")
		return &analysisStatus, true, nil
	case analysisStatus.isStatusFailedOrCanceled():
		return nil, false, fmt.Errorf("%w: status %s, %s", errDIAnalysisFailed, analysisStatus.Status, analysisStatus.Error)
	case analysisStatus.isStatusInProgress():
		logger.Log(ctx, logctx.LevelTrace, "Analysis running")
	default:
		logger.WarnContext(ctx, "Unexpected analysis status, trying again", slog.String("status", analysisStatus.Status))
	}

	return nil, false, nil
}

// doWithRetry sends the request created by newRequest until the response is not retryable. Transport errors,
// 408, 429 and 5xx responses are retried with exponential backoff and jitter, honoring a Retry-After header.
// Other 4xx responses are returned as *diHTTPError. Retrying ends when ctx is done.
func (c *diClient) doWithRetry(ctx context.Context, newRequest func(ctx context.Context) (*http.Request, error)) (*diResponse, error) {
	for attempt := 0; ; attempt++ {
		req, newRequestErr := newRequest(ctx)
		if newRequestErr != nil {
			return nil, fmt.Errorf("failed to create HTTP request: %w", newRequestErr)
		}
		req.Header.Set("Ocp-Apim-Subscription-Key", c.key)

		resp, doErr := c.do(req)
		var delay time.Duration
		switch {
		case doErr != nil:
			if ctx.Err() != nil {
				return nil, fmt.Errorf("HTTP %s request: %w", req.Method, ctx.Err())
			}
			delay = c.backoff(attempt)
			logctx.From(ctx).DebugContext(ctx, "HTTP request failed, retrying",
				slog.String("method", req.Method), slog.Duration("delay", delay), slog.Any("error", doErr))
		case isRetryableHTTPStatus(resp.statusCode):
			delay = c.backoff(attempt)
			if retryAfter, ok := parseRetryAfter(resp.header); ok {
				delay = withJitter(retryAfter)
			}
			logctx.From(ctx).DebugContext(ctx, "HTTP request returned retryable status, retrying",
				slog.String("method", req.Method), slog.Int("status", resp.statusCode), slog.Duration("delay", delay))
		case resp.statusCode >= http.StatusBadRequest:
			return nil, &diHTTPError{statusCode: resp.statusCode, body: truncateBody(resp.body)}
		default:
			return resp, nil
		}

		if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
			return nil, sleepErr
		}
	}
}

func (c *diClient) do(req *http.Request) (*diResponse, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("failed to read response body: %w", readErr)
	}

	return &diResponse{statusCode: resp.StatusCode, header: resp.Header, body: body}, nil
}

// backoff returns the exponential backoff with jitter for the given 0-based retry attempt.
func (c *diClient) backoff(attempt int) time.Duration {
	delay := c.pollInterval
	for range attempt {
		if delay >= c.maxBackoff {
			break
		}
		delay *= 2
	}

	return withJitter(min(delay, c.maxBackoff))
}

// withJitter adds a random duration of up to 20 % to d.
func withJitter(d time.Duration) time.Duration {
	maxJitter := int64(d) / diJitterFractionDivisor
	if maxJitter <= 0 {
		return d
	}

	return d + time.Duration(rand.Int64N(maxJitter+1))
}

func isRetryableHTTPStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests ||
		statusCode == http.StatusRequestTimeout ||
		statusCode >= http.StatusInternalServerError
}

// parseRetryAfter reads a Retry-After header given in seconds or as HTTP date.
func parseRetryAfter(header http.Header) (time.Duration, bool) {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second, true
	}
	if date, err := http.ParseTime(value); err == nil {
		return max(time.Until(date), 0), true
	}

	return 0, false
}

func truncateBody(body []byte) string {
	if len(body) <= diMaxErrorBodyBytes {
		return string(body)
	}

	return strings.ToValidUTF8(string(body[:diMaxErrorBodyBytes]), "") + truncationSuffix
}

// sleepContext waits for d or until ctx is done, whichever happens first.
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
