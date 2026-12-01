// Package docintel is a small client for the Azure AI Document Intelligence REST API (prebuilt-invoice model,
// API version 2024-11-30) and the types of its analyze results.
package docintel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	// modelID See https://learn.microsoft.com/en-us/azure/ai-services/document-intelligence/model-overview for a list of all models.
	modelID = "prebuilt-invoice"

	// APIVersion is the Document Intelligence REST API version this client speaks.
	APIVersion = "2024-11-30"

	defaultPollInterval = 1 * time.Second
	defaultMaxBackoff   = 30 * time.Second
	// responseHeaderTimeout bounds the wait for a response after the request was sent, so that a hung request
	// is retried. Nothing bounds a single request as a whole: a slow upload must not be cut off.
	responseHeaderTimeout = 30 * time.Second
	// maxRetryAfter caps a Retry-After of the server, so that a bogus value cannot stall the run.
	maxRetryAfter         = time.Minute
	maxErrorBodyBytes     = 1024
	jitterFractionDivisor = 5 // jitter adds up to 1/5 (20 %) of a delay
	truncationSuffix      = "..."
)

var (
	// ErrAnalysisFailed is returned when Document Intelligence reports the analysis as failed or canceled.
	ErrAnalysisFailed = errors.New("document analysis failed")
	// ErrUnexpectedResponse is returned for responses that neither indicate success nor a retryable condition.
	ErrUnexpectedResponse = errors.New("unexpected Document Intelligence response")
)

// HTTPError is returned for non-retryable HTTP error statuses, e.g. 400, 401, 403 or 404.
type HTTPError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int
	// Body is the (possibly truncated) response body.
	Body string
}

// Error implements the error interface.
func (e *HTTPError) Error() string {
	return fmt.Sprintf("Document Intelligence request failed with HTTP status %d: %s", e.StatusCode, e.Body)
}

// Config configures the access to Azure AI Document Intelligence.
type Config struct {
	// Endpoint is the resource endpoint, e.g. https://<name>.cognitiveservices.azure.com.
	Endpoint string
	// Key is the resource key, sent as Ocp-Apim-Subscription-Key.
	Key string
	// Timeout is the overall deadline for analyzing one document (upload and polling). <= 0 means no deadline.
	Timeout time.Duration
}

// Client talks to the Azure AI Document Intelligence REST API. It is safe for concurrent use.
type Client struct {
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

// New returns a client for the Document Intelligence resource described by cfg.
func New(cfg Config) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // net/http declares it so
	transport.ResponseHeaderTimeout = responseHeaderTimeout

	return &Client{
		hc:           &http.Client{Transport: transport},
		endpoint:     strings.TrimRight(cfg.Endpoint, "/"),
		key:          cfg.Key,
		timeout:      cfg.Timeout,
		pollInterval: defaultPollInterval,
		maxBackoff:   defaultMaxBackoff,
		sleep:        sleepContext,
	}
}

// response is a fully read HTTP response.
type response struct {
	statusCode int
	header     http.Header
	body       []byte
}

// Analyze submits the document at filePath to the prebuilt-invoice model and waits for the analysis to complete.
// Retryable failures (transport errors, 408, 429, 5xx) are retried until the configured timeout or ctx ends.
func (c *Client) Analyze(ctx context.Context, filePath string) (*AnalyzeResult, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	result, err := c.analyze(ctx, filePath)
	if err != nil && errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("document analysis did not complete within %s: %w", c.timeout, err)
	}

	return result, err
}

func (c *Client) analyze(ctx context.Context, filePath string) (*AnalyzeResult, error) {
	runningAnalysisURL, enqueueErr := c.enqueueAnalysis(ctx, filePath)
	if enqueueErr != nil {
		return nil, enqueueErr
	}

	pollResult, pollErr := c.pollUntilCompletion(ctx, runningAnalysisURL)
	if pollErr != nil {
		return nil, pollErr
	}
	if pollResult.AnalyzeResult == nil {
		return nil, fmt.Errorf("%w: analyzeResult is missing", ErrUnexpectedResponse)
	}
	logctx.From(ctx).DebugContext(ctx, "Analysis done", slog.Int("documents", len(pollResult.AnalyzeResult.Documents)))

	return pollResult.AnalyzeResult, nil
}

func (c *Client) enqueueAnalysis(ctx context.Context, filePath string) (*url.URL, error) {
	diURL := fmt.Sprintf("%s/documentintelligence/documentModels/%s:analyze?api-version=%s", c.endpoint, modelID, APIVersion)
	newRequest := func(ctx context.Context) (*http.Request, error) {
		return newUploadRequest(ctx, diURL, filePath)
	}

	logctx.From(ctx).Log(ctx, logctx.LevelTrace, "Submitting file for analysis")
	resp, err := c.doWithRetry(ctx, newRequest)
	if err != nil {
		return nil, err
	}
	if resp.statusCode != http.StatusAccepted {
		return nil, fmt.Errorf("%w: analyze request returned HTTP status %d: %s", ErrUnexpectedResponse, resp.statusCode, truncateBody(resp.body))
	}

	operationLocation := resp.header.Get("Operation-Location")
	logctx.From(ctx).DebugContext(ctx, "Analysis submitted", slog.String("operation_location", operationLocation))
	if operationLocation == "" {
		return nil, fmt.Errorf("%w: Operation-Location header missing", ErrUnexpectedResponse)
	}

	operationURL, parseErr := url.Parse(operationLocation)
	if parseErr != nil {
		return nil, fmt.Errorf("%w: invalid Operation-Location header: %w", ErrUnexpectedResponse, parseErr)
	}

	return operationURL, nil
}

// newUploadRequest returns a POST request streaming the file at filePath as body. The file is opened anew for
// every request, so that retries send the whole file again; the transport closes it after sending.
func newUploadRequest(ctx context.Context, url, filePath string) (*http.Request, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file to analyze: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("failed to stat file to analyze: %w", err), file.Close())
	}

	var body io.ReadCloser = file
	if info.Size() == 0 {
		// A zero ContentLength with a non-nil body would mean "unknown length".
		body = http.NoBody
		_ = file.Close()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return nil, errors.Join(err, body.Close())
	}
	req.ContentLength = info.Size()
	req.GetBody = func() (io.ReadCloser, error) { return os.Open(filePath) }
	req.Header.Set("Content-Type", "application/octet-stream")

	return req, nil
}

func (c *Client) pollUntilCompletion(ctx context.Context, pollingURL *url.URL) (*analysisStatus, error) {
	newRequest := func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, pollingURL.String(), nil)
	}

	for {
		resp, err := c.doWithRetry(ctx, newRequest)
		if err != nil {
			return nil, err
		}
		status, done, evalErr := evaluatePollResponse(ctx, resp)
		if done || evalErr != nil {
			return status, evalErr
		}

		delay := c.pollInterval
		if retryAfter, ok := parseRetryAfter(resp.header); ok {
			delay = max(delay, retryAfter)
		}
		if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
			return nil, sleepErr
		}
	}
}

// evaluatePollResponse returns done=true with the status once the analysis succeeded, or an error if it failed,
// was canceled or the response is unexpected. done=false means the analysis is still in progress.
func evaluatePollResponse(ctx context.Context, resp *response) (*analysisStatus, bool, error) {
	if resp.statusCode != http.StatusOK {
		return nil, false, fmt.Errorf("%w: polling returned HTTP status %d: %s", ErrUnexpectedResponse, resp.statusCode, truncateBody(resp.body))
	}

	var status analysisStatus
	if unmarshalErr := json.Unmarshal(resp.body, &status); unmarshalErr != nil {
		return nil, false, fmt.Errorf("%w: failed to parse polling response: %w", ErrUnexpectedResponse, unmarshalErr)
	}

	logger := logctx.From(ctx)
	switch {
	case status.isStatusSucceeded():
		logger.DebugContext(ctx, "Analysis succeeded")
		return &status, true, nil
	case status.isStatusFailedOrCanceled():
		return nil, false, fmt.Errorf("%w: status %s, %s", ErrAnalysisFailed, status.Status, status.Error)
	case status.isStatusInProgress():
		logger.Log(ctx, logctx.LevelTrace, "Analysis running")
	default:
		logger.WarnContext(ctx, "Unexpected analysis status, trying again", slog.String("status", status.Status))
	}

	return nil, false, nil
}

// doWithRetry sends the request created by newRequest until the response is not retryable. Transport errors,
// 408, 429 and 5xx responses are retried with exponential backoff and jitter, or after a longer Retry-After.
// Other 4xx responses are returned as *HTTPError, permanent transport errors (see isPermanent) as they are.
// Retrying ends when ctx is done; the error then includes the error of the last attempt.
func (c *Client) doWithRetry(ctx context.Context, newRequest func(ctx context.Context) (*http.Request, error)) (*response, error) {
	var lastErr error
	for attempt := 0; ; attempt++ {
		req, newRequestErr := newRequest(ctx)
		if newRequestErr != nil {
			return nil, fmt.Errorf("failed to create HTTP request: %w", newRequestErr)
		}
		req.Header.Set("Ocp-Apim-Subscription-Key", c.key)

		resp, doErr := c.do(req)
		var delay time.Duration
		switch {
		case doErr != nil && ctx.Err() != nil:
			return nil, withLastAttempt(fmt.Errorf("HTTP %s request: %w", req.Method, ctx.Err()), lastErr)
		case doErr != nil && isPermanent(doErr):
			return nil, fmt.Errorf("HTTP %s request failed: %w", req.Method, doErr)
		case doErr != nil:
			lastErr = doErr
			delay = c.backoff(attempt)
		case isRetryableHTTPStatus(resp.statusCode):
			lastErr = fmt.Errorf("HTTP status %d: %s", resp.statusCode, truncateBody(resp.body))
			delay = c.backoff(attempt)
			if retryAfter, ok := parseRetryAfter(resp.header); ok {
				delay = max(delay, withJitter(retryAfter))
			}
		case resp.statusCode >= http.StatusBadRequest:
			return nil, &HTTPError{StatusCode: resp.statusCode, Body: truncateBody(resp.body)}
		default:
			return resp, nil
		}

		logctx.From(ctx).WarnContext(ctx, "HTTP request failed, retrying",
			slog.String("method", req.Method), slog.Duration("delay", delay), slog.Any("error", lastErr))
		if sleepErr := c.sleep(ctx, delay); sleepErr != nil {
			return nil, withLastAttempt(sleepErr, lastErr)
		}
	}
}

// withLastAttempt adds lastErr, the error of the last attempt before retrying ended with err, to err.
func withLastAttempt(err, lastErr error) error {
	if lastErr == nil {
		return err
	}

	return fmt.Errorf("%w (last attempt: %w)", err, lastErr)
}

// isPermanent reports whether the transport error err will not go away by retrying: an untrusted or invalid
// server certificate, an unknown host or an unsupported URL scheme.
func isPermanent(err error) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}
	if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
		return true
	}
	// net/http has no error type for it.
	return strings.Contains(err.Error(), "unsupported protocol scheme")
}

func (c *Client) do(req *http.Request) (*response, error) {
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

	return &response{statusCode: resp.StatusCode, header: resp.Header, body: body}, nil
}

// backoff returns the exponential backoff with jitter for the given 0-based retry attempt.
func (c *Client) backoff(attempt int) time.Duration {
	delay := min(c.pollInterval, c.maxBackoff)
	for range attempt {
		delay = min(delay*2, c.maxBackoff)
	}

	return withJitter(delay)
}

// withJitter adds a random duration of up to 20 % to d, which must not be negative.
func withJitter(d time.Duration) time.Duration {
	return d + time.Duration(rand.Int64N(int64(d)/jitterFractionDivisor+1)) //nolint:gosec // jitter needs no cryptographic randomness
}

func isRetryableHTTPStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests ||
		statusCode == http.StatusRequestTimeout ||
		statusCode >= http.StatusInternalServerError
}

// parseRetryAfter reads a Retry-After header given in seconds or as HTTP date, capped at maxRetryAfter.
func parseRetryAfter(header http.Header) (time.Duration, bool) {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0, false
	}
	// A number too large for uint64 is ErrRange with the maximum, which the cap handles.
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		return time.Duration(min(seconds, uint64(maxRetryAfter/time.Second))) * time.Second, true
	}
	if date, err := http.ParseTime(value); err == nil {
		return min(max(time.Until(date), 0), maxRetryAfter), true
	}

	return 0, false
}

func truncateBody(body []byte) string {
	if len(body) <= maxErrorBodyBytes {
		return string(body)
	}

	return strings.ToValidUTF8(string(body[:maxErrorBodyBytes]), "") + truncationSuffix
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
