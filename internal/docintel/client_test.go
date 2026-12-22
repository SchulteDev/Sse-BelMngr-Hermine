package docintel

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/logctx"
)

const (
	testDIKey             = "test-key"
	testOperationPath     = "/documentintelligence/documentModels/prebuilt-invoice/analyzeResults/test-result-id"
	testAnalyzePath       = "/documentintelligence/documentModels/prebuilt-invoice:analyze"
	testRunningBody       = `{"status":"running"}`
	testSucceededBodyJSON = `{"status":"succeeded","analyzeResult":{"apiVersion":"2024-11-30","documents":[{"docType":"invoice"}]}}`

	testDataDirectoryName  = "testdata"
	invoiceExampleFileName = "Azure DI example english invoice.png"
)

func TestClient_Analyze_live(t *testing.T) {
	diEndpoint := os.Getenv("DI_ENDPOINT")
	diKey := os.Getenv("DI_KEY")
	if diEndpoint == "" || diKey == "" {
		t.Skip("Skipping test because DI_ENDPOINT and/or DI_KEY is not set")
	}

	client := New(Config{Endpoint: diEndpoint, Key: diKey, Timeout: 5 * time.Minute})
	invoiceFilePath := filepath.Join(testDataDirectoryName, invoiceExampleFileName)
	diAr, analysisErr := client.Analyze(t.Context(), invoiceFilePath)

	require.NoError(t, analysisErr)
	require.NotNil(t, diAr)
	require.Len(t, diAr.Documents, 1)
	assert.Equal(t, DocTypeInvoice, diAr.Documents[0].DocType)
}

type fakeDIServer struct {
	t              *testing.T
	analyzeReplies []fakeReply
	pollReplies    []fakeReply

	mu              sync.Mutex
	analyzeRequests int
	pollRequests    int
	analyzeBodies   [][]byte
	contentLengths  []int64
}

type fakeReply struct {
	status     int
	body       string
	retryAfter string
}

func (f *fakeDIServer) requestCounts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.analyzeRequests, f.pollRequests
}

func (f *fakeDIServer) start() *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(f.t, testDIKey, r.Header.Get("Ocp-Apim-Subscription-Key"))

		f.mu.Lock()
		var reply fakeReply
		switch {
		case r.Method == http.MethodPost && r.URL.Path == testAnalyzePath:
			body, readErr := io.ReadAll(r.Body)
			assert.NoError(f.t, readErr)
			f.analyzeBodies = append(f.analyzeBodies, body)
			f.contentLengths = append(f.contentLengths, r.ContentLength)
			reply = fakeReply{status: http.StatusAccepted}
			if f.analyzeRequests < len(f.analyzeReplies) {
				reply = f.analyzeReplies[f.analyzeRequests]
			}
			f.analyzeRequests++
		case r.Method == http.MethodGet && r.URL.Path == testOperationPath:
			reply = f.pollReplies[min(f.pollRequests, len(f.pollReplies)-1)]
			f.pollRequests++
		default:
			reply = fakeReply{status: http.StatusNotFound}
		}
		f.mu.Unlock()

		if reply.status == http.StatusAccepted {
			w.Header().Set("Operation-Location", "http://"+r.Host+testOperationPath+"?api-version="+APIVersion)
		}
		if reply.retryAfter != "" {
			w.Header().Set("Retry-After", reply.retryAfter)
		}
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	f.t.Cleanup(server.Close)

	return server
}

func newTestClient(endpoint string) *Client {
	client := New(Config{Endpoint: endpoint, Key: testDIKey, Timeout: 5 * time.Second})
	client.pollInterval = time.Millisecond
	client.maxBackoff = 5 * time.Millisecond

	return client
}

// recordSleeps makes the client's sleep return at once.
func recordSleeps(client *Client) *[]time.Duration {
	var sleeps []time.Duration
	client.sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return ctx.Err()
	}

	return &sleeps
}

func analyzeTestInvoice(t *testing.T, client *Client) (*AnalyzeResult, error) {
	t.Helper()

	invoiceFilePath := filepath.Join(testDataDirectoryName, invoiceExampleFileName)

	return client.Analyze(t.Context(), invoiceFilePath)
}

func TestClient_succeedsAfterRunning(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
		{status: http.StatusOK, body: `{"status":"notStarted"}`},
		{status: http.StatusOK, body: testRunningBody},
		{status: http.StatusOK, body: testSucceededBodyJSON},
	}}
	client := newTestClient(fake.start().URL)
	sleeps := recordSleeps(client)

	result, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	require.Len(t, result.Documents, 1)
	assert.Equal(t, DocTypeInvoice, result.Documents[0].DocType)
	_, pollRequests := fake.requestCounts()
	assert.Equal(t, 3, pollRequests)
	assert.Equal(t, []time.Duration{client.pollInterval, client.pollInterval}, *sleeps)
}

func TestClient_failedStatusIsTerminal(t *testing.T) {
	for _, status := range []string{statusFailed, statusCanceled} {
		t.Run(status, func(t *testing.T) {
			fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
				{status: http.StatusOK, body: testRunningBody},
				{status: http.StatusOK, body: `{"status":"` + status + `","error":{"code":"InvalidRequest","message":"Invalid request.","innererror":{"code":"InvalidContent","message":"The file is corrupted or format is unsupported."}}}`},
				{status: http.StatusOK, body: testSucceededBodyJSON},
			}}
			client := newTestClient(fake.start().URL)

			result, err := analyzeTestInvoice(t, client)

			require.ErrorIs(t, err, errAnalysisFailed)
			assert.Nil(t, result)
			require.ErrorContains(t, err, "InvalidRequest")
			require.ErrorContains(t, err, "The file is corrupted or format is unsupported.")
			_, pollRequests := fake.requestCounts()
			assert.Equal(t, 2, pollRequests, "polling must stop at status %s", status)
		})
	}
}

func TestClient_honorsRetryAfterOn429(t *testing.T) {
	tooManyRequests := fakeReply{status: http.StatusTooManyRequests, retryAfter: "3", body: `{"error":{"code":"429","message":"Rate limit is exceeded."}}`}
	fake := &fakeDIServer{
		t:              t,
		analyzeReplies: []fakeReply{tooManyRequests},
		pollReplies: []fakeReply{
			{status: http.StatusServiceUnavailable},
			tooManyRequests,
			{status: http.StatusOK, body: testSucceededBodyJSON},
		},
	}
	client := newTestClient(fake.start().URL)
	sleeps := recordSleeps(client)

	result, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	require.NotNil(t, result)
	analyzeRequests, pollRequests := fake.requestCounts()
	assert.Equal(t, 2, analyzeRequests, "analyze request must be retried after 429")
	assert.Equal(t, 3, pollRequests)
	require.Len(t, *sleeps, 3)
	assertDelayWithJitter(t, 3*time.Second, (*sleeps)[0])
	assertDelayWithJitter(t, client.pollInterval, (*sleeps)[1])
	assertDelayWithJitter(t, 3*time.Second, (*sleeps)[2])
}

func TestClient_nonRetryableStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
				{status: status, body: `{"error":{"code":"` + http.StatusText(status) + `"}}`},
				{status: http.StatusOK, body: testSucceededBodyJSON},
			}}
			client := newTestClient(fake.start().URL)

			result, err := analyzeTestInvoice(t, client)

			httpErr, isHTTPErr := errors.AsType[*httpError](err)
			require.True(t, isHTTPErr, "error %v must be an *httpError", err)
			assert.Equal(t, status, httpErr.statusCode)
			assert.Nil(t, result)
			_, pollRequests := fake.requestCounts()
			assert.Equal(t, 1, pollRequests, "polling must stop at HTTP status %d", status)
		})
	}
}

func TestClient_analyzeRequestUnauthorized(t *testing.T) {
	fake := &fakeDIServer{t: t, analyzeReplies: []fakeReply{{status: http.StatusUnauthorized}}}
	client := newTestClient(fake.start().URL)

	_, err := analyzeTestInvoice(t, client)

	httpErr, isHTTPErr := errors.AsType[*httpError](err)
	require.True(t, isHTTPErr, "error %v must be an *httpError", err)
	assert.Equal(t, http.StatusUnauthorized, httpErr.statusCode)
	analyzeRequests, pollRequests := fake.requestCounts()
	assert.Equal(t, 1, analyzeRequests)
	assert.Equal(t, 0, pollRequests)
}

func TestClient_deadlineExceeded(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testRunningBody}}}
	client := newTestClient(fake.start().URL)
	client.timeout = 50 * time.Millisecond
	errNoDeadline := errors.New("still polling long after the deadline")
	polls := 0
	client.sleep = func(ctx context.Context, d time.Duration) error {
		if polls++; polls > 1000 { // fails fast instead of polling forever if the deadline is not applied
			return errNoDeadline
		}
		return sleepContext(ctx, d)
	}

	start := time.Now()
	result, err := analyzeTestInvoice(t, client)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, result)
	require.ErrorContains(t, err, "did not complete within 50ms")
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestClient_canceledContext(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testRunningBody}}}
	client := newTestClient(fake.start().URL)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := client.Analyze(ctx, filepath.Join(testDataDirectoryName, invoiceExampleFileName))

	require.ErrorIs(t, err, context.Canceled)
}

// TestClient_cancelAfterHungRequestIsNoTimeout: net/http's response header timeout matches context.DeadlineExceeded too.
func TestClient_cancelAfterHungRequestIsNoTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srvConn, cliConn := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, srvConn) }() // reads the upload, but never answers
		client := New(Config{Endpoint: "http://di.example", Key: testDIKey, Timeout: time.Hour})
		transport, isTransport := client.hc.Transport.(*http.Transport)
		require.True(t, isTransport)
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return cliConn, nil }
		ctx, cancel := context.WithCancel(t.Context())
		client.sleep = func(ctx context.Context, _ time.Duration) error {
			cancel()
			return ctx.Err()
		}

		_, err := client.Analyze(ctx, filepath.Join(testDataDirectoryName, invoiceExampleFileName))

		require.ErrorIs(t, err, context.Canceled)
		require.ErrorContains(t, err, "(last attempt: ")
		require.ErrorContains(t, err, "timeout awaiting response headers")
		assert.NotContains(t, err.Error(), "did not complete within")
	})
}

func TestClient_backoff(t *testing.T) {
	client := New(Config{})
	client.pollInterval = time.Second
	client.maxBackoff = 10 * time.Second

	assertDelayWithJitter(t, time.Second, client.backoff(0))
	assertDelayWithJitter(t, 2*time.Second, client.backoff(1))
	assertDelayWithJitter(t, 8*time.Second, client.backoff(3))
	assertDelayWithJitter(t, 10*time.Second, client.backoff(4))
	assertDelayWithJitter(t, 10*time.Second, client.backoff(100))
}

func Test_parseRetryAfter(t *testing.T) {
	tests := []struct {
		value    string
		expected time.Duration
		ok       bool
	}{
		{value: "", ok: false},
		{value: "5", expected: 5 * time.Second, ok: true},
		{value: " 0 ", expected: 0, ok: true},
		{value: "-1", ok: false},
		{value: "soon", ok: false},
		{value: "Wed, 21 Oct 2015 07:28:00 GMT", expected: 0, ok: true},
		{value: "60", expected: maxRetryAfter, ok: true},
		{value: "61", expected: maxRetryAfter, ok: true},
		{value: "9223372036", expected: maxRetryAfter, ok: true},              // overflowed time.Duration
		{value: "99999999999999999999999", expected: maxRetryAfter, ok: true}, // overflows uint64
		{value: time.Now().Add(time.Hour).UTC().Format(http.TimeFormat), expected: maxRetryAfter, ok: true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			header := http.Header{}
			header.Set("Retry-After", tt.value)
			d, ok := parseRetryAfter(header)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.expected, d)
		})
	}
}

func Test_sleepContext(t *testing.T) {
	require.NoError(t, sleepContext(t.Context(), time.Millisecond))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, sleepContext(ctx, time.Hour), context.Canceled)
}

func assertDelayWithJitter(t *testing.T, expected, actual time.Duration) {
	t.Helper()

	assert.GreaterOrEqual(t, actual, expected)
	assert.LessOrEqual(t, actual, expected+expected/jitterFractionDivisor)
}

func TestClient_streamsFileOnEveryAttempt(t *testing.T) {
	tooManyRequests := fakeReply{status: http.StatusTooManyRequests, retryAfter: "0"}
	fake := &fakeDIServer{
		t:              t,
		analyzeReplies: []fakeReply{tooManyRequests},
		pollReplies:    []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}},
	}
	client := newTestClient(fake.start().URL)
	recordSleeps(client)

	_, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	invoice, readErr := os.ReadFile(filepath.Join(testDataDirectoryName, invoiceExampleFileName))
	require.NoError(t, readErr)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.analyzeBodies, 2)
	for i, body := range fake.analyzeBodies {
		assert.Equal(t, invoice, body, "attempt %d must send the whole file", i+1)
		assert.EqualValues(t, len(invoice), fake.contentLengths[i], "attempt %d must send the Content-Length", i+1)
	}
}

func TestClient_emptyFile(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}}}
	client := newTestClient(fake.start().URL)
	emptyFile := filepath.Join(t.TempDir(), "empty.pdf")
	require.NoError(t, os.WriteFile(emptyFile, nil, 0o600))

	_, err := client.Analyze(t.Context(), emptyFile)

	require.NoError(t, err)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	assert.Equal(t, []int64{0}, fake.contentLengths)
}

func TestClient_missingFile(t *testing.T) {
	fake := &fakeDIServer{t: t}
	client := newTestClient(fake.start().URL)

	_, err := client.Analyze(t.Context(), filepath.Join(t.TempDir(), "missing.pdf"))

	require.ErrorIs(t, err, os.ErrNotExist)
	analyzeRequests, _ := fake.requestCounts()
	assert.Equal(t, 0, analyzeRequests, "nothing must be sent")
}

func TestClient_retriesWithExponentialBackoff(t *testing.T) {
	unavailable := fakeReply{status: http.StatusServiceUnavailable}
	fake := &fakeDIServer{
		t:              t,
		analyzeReplies: []fakeReply{unavailable, unavailable, {status: http.StatusInternalServerError}},
		pollReplies:    []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}},
	}
	client := newTestClient(fake.start().URL)
	client.pollInterval = time.Second
	client.maxBackoff = 3 * time.Second
	sleeps := recordSleeps(client)

	_, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	analyzeRequests, _ := fake.requestCounts()
	assert.Equal(t, 4, analyzeRequests)
	require.Len(t, *sleeps, 3)
	assertDelayWithJitter(t, time.Second, (*sleeps)[0])
	assertDelayWithJitter(t, 2*time.Second, (*sleeps)[1])
	assertDelayWithJitter(t, 3*time.Second, (*sleeps)[2])
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestClient_retriesTransportErrors(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}}}
	client := newTestClient(fake.start().URL)
	sleeps := recordSleeps(client)
	failures := 1
	client.hc.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if failures > 0 {
			failures--
			return nil, errors.New("connection reset by peer")
		}
		return http.DefaultTransport.RoundTrip(req)
	})

	result, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	assert.Len(t, result.Documents, 1)
	analyzeRequests, _ := fake.requestCounts()
	assert.Equal(t, 1, analyzeRequests, "the failed attempt did not reach the server")
	require.Len(t, *sleeps, 1)
	assertDelayWithJitter(t, client.pollInterval, (*sleeps)[0])
}

func TestClient_transportErrorAfterCancelIsNotRetried(t *testing.T) {
	client := newTestClient("http://di.invalid")
	sleeps := recordSleeps(client)
	ctx, cancel := context.WithCancel(t.Context())
	client.hc.Transport = roundTripperFunc(func(*http.Request) (*http.Response, error) {
		cancel()
		return nil, errors.New("connection reset by peer")
	})

	_, err := client.Analyze(ctx, filepath.Join(testDataDirectoryName, invoiceExampleFileName))

	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "HTTP POST request")
	assert.Empty(t, *sleeps)
}

func TestClient_unexpectedResponses(t *testing.T) {
	operationLocation := func(r *http.Request) string { return "http://" + r.Host + testOperationPath }
	tests := []struct {
		name    string
		analyze func(w http.ResponseWriter, r *http.Request)
		poll    func(w http.ResponseWriter)
		wantErr string
	}{
		{
			name:    "analyze not accepted",
			analyze: func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
			wantErr: "analyze request returned HTTP status 200: ok",
		},
		{
			name:    "Operation-Location missing",
			analyze: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) },
			wantErr: "Operation-Location header missing",
		},
		{
			name: "Operation-Location invalid",
			analyze: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Operation-Location", "http://[::1")
				w.WriteHeader(http.StatusAccepted)
			},
			wantErr: "invalid Operation-Location header",
		},
		{
			name: "polling not OK",
			poll: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusNoContent)
			},
			wantErr: "polling returned HTTP status 204",
		},
		{
			name:    "polling response not JSON",
			poll:    func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) },
			wantErr: "failed to parse polling response",
		},
		{
			name:    "analyzeResult missing",
			poll:    func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"status":"succeeded"}`)) },
			wantErr: "analyzeResult is missing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && tt.analyze != nil:
					tt.analyze(w, r)
				case r.Method == http.MethodPost:
					w.Header().Set("Operation-Location", operationLocation(r))
					w.WriteHeader(http.StatusAccepted)
				default:
					tt.poll(w)
				}
			}))
			t.Cleanup(server.Close)
			client := newTestClient(server.URL)
			sleeps := recordSleeps(client)

			result, err := analyzeTestInvoice(t, client)

			require.ErrorIs(t, err, errUnexpectedResponse)
			require.ErrorContains(t, err, tt.wantErr)
			assert.Nil(t, result)
			assert.Empty(t, *sleeps, "unexpected responses are not retried")
		})
	}
}

func TestClient_invalidEndpoint(t *testing.T) {
	client := newTestClient("http://in valid")
	sleeps := recordSleeps(client)

	_, err := analyzeTestInvoice(t, client)

	require.ErrorContains(t, err, "failed to create HTTP request")
	assert.Empty(t, *sleeps)
}

func Test_evaluatePollResponse_logsUnexpectedStatus(t *testing.T) {
	tests := []struct {
		status      string
		wantWarning bool
	}{
		{status: statusNotStarted, wantWarning: false},
		{status: statusRunning, wantWarning: false},
		{status: "paused", wantWarning: true},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			var logs bytes.Buffer
			ctx := logctx.With(t.Context(), slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

			status, done, err := evaluatePollResponse(ctx, &response{statusCode: http.StatusOK, body: []byte(`{"status":"` + tt.status + `"}`)})

			require.NoError(t, err)
			assert.False(t, done, "status %s means the analysis is not done", tt.status)
			assert.Nil(t, status)
			if tt.wantWarning {
				assert.Contains(t, logs.String(), `level=WARN msg="Unexpected analysis status, trying again" status=paused`)
			} else {
				assert.NotContains(t, logs.String(), "level=WARN")
				assert.Contains(t, logs.String(), `msg="Analysis running"`)
			}
		})
	}
}

func Test_httpError_Error(t *testing.T) {
	err := &httpError{statusCode: http.StatusUnauthorized, body: `{"error":"denied"}`}

	assert.Equal(t, `Document Intelligence request failed with HTTP status 401: {"error":"denied"}`, err.Error())
}

func Test_withJitter(t *testing.T) {
	assert.Equal(t, time.Duration(0), withJitter(0))
	assert.Equal(t, time.Duration(4), withJitter(4), "less than 5 leaves no room for jitter")
	for range 100 {
		assert.Contains(t, []time.Duration{5, 6}, withJitter(5))
		assertDelayWithJitter(t, time.Second, withJitter(time.Second))
	}
}

func Test_isRetryableHTTPStatus(t *testing.T) {
	tests := map[int]bool{
		http.StatusOK:                  false,
		http.StatusBadRequest:          false,
		http.StatusNotFound:            false,
		http.StatusRequestTimeout:      true,
		http.StatusTooManyRequests:     true,
		499:                            false,
		http.StatusInternalServerError: true,
		http.StatusServiceUnavailable:  true,
	}
	for status, want := range tests {
		assert.Equal(t, want, isRetryableHTTPStatus(status), "HTTP status %d", status)
	}
}

func Test_truncateBody(t *testing.T) {
	atLimit := strings.Repeat("a", maxErrorBodyBytes)
	assert.Equal(t, atLimit, truncateBody([]byte(atLimit)))
	assert.Equal(t, atLimit+"...", truncateBody([]byte(atLimit+"b")))
	// A multi-byte rune cut at the limit is dropped instead of leaving invalid UTF-8.
	assert.Equal(t, atLimit[1:]+"...", truncateBody([]byte(atLimit[1:]+"ä")))
}

func TestClient_permanentTransportErrorsAreNotRetried(t *testing.T) {
	t.Run("untrusted certificate", func(t *testing.T) {
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
		}))
		server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError) // the failing handshake
		server.StartTLS()
		t.Cleanup(server.Close)
		client := newTestClient(server.URL)
		sleeps := recordSleeps(client)

		_, err := analyzeTestInvoice(t, client)

		_, isCertErr := errors.AsType[*tls.CertificateVerificationError](err)
		assert.True(t, isCertErr, "error %v must be a certificate error", err)
		assert.Empty(t, *sleeps)
	})

	t.Run("unknown host", func(t *testing.T) {
		client := newTestClient("https://di.invalid")
		sleeps := recordSleeps(client)
		client.hc.Transport = roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "di.invalid", IsNotFound: true}}
		})

		_, err := analyzeTestInvoice(t, client)

		require.ErrorContains(t, err, "HTTP POST request failed")
		require.ErrorContains(t, err, "lookup di.invalid: no such host")
		assert.Empty(t, *sleeps)
	})

	t.Run("unsupported scheme", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Operation-Location", "ftp://di.example"+testOperationPath)
			w.WriteHeader(http.StatusAccepted)
		}))
		t.Cleanup(server.Close)
		client := newTestClient(server.URL)
		sleeps := recordSleeps(client)

		_, err := analyzeTestInvoice(t, client)

		require.ErrorContains(t, err, "HTTP GET request failed")
		require.ErrorContains(t, err, `unsupported protocol scheme "ftp"`)
		assert.Empty(t, *sleeps)
	})
}

func TestClient_temporaryDNSErrorIsRetried(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}}}
	client := newTestClient(fake.start().URL)
	sleeps := recordSleeps(client)
	failures := 1
	client.hc.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if failures > 0 {
			failures--
			return nil, &net.DNSError{Err: "server misbehaving", Name: "di.example", IsTemporary: true}
		}
		return http.DefaultTransport.RoundTrip(req)
	})

	_, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	assert.Len(t, *sleeps, 1)
}

func TestClient_deadlineErrorIncludesLastAttempt(t *testing.T) {
	tests := []struct {
		name      string
		transport http.RoundTripper
		want      string
	}{
		{
			name: "retryable status",
			transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("busy"))}, nil
			}),
			want: "(last attempt: HTTP status 503: busy)",
		},
		{
			name: "transport error",
			transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			}),
			want: `: connection refused)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient("http://di.example")
			client.timeout = 50 * time.Millisecond
			client.hc.Transport = tt.transport

			_, err := analyzeTestInvoice(t, client)

			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorContains(t, err, "did not complete within 50ms")
			require.ErrorContains(t, err, "(last attempt: ")
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestClient_logsRetriesAsWarning(t *testing.T) {
	fake := &fakeDIServer{
		t:              t,
		analyzeReplies: []fakeReply{{status: http.StatusServiceUnavailable, body: "busy"}},
		pollReplies:    []fakeReply{{status: http.StatusOK, body: testSucceededBodyJSON}},
	}
	client := newTestClient(fake.start().URL)
	recordSleeps(client)
	var logs bytes.Buffer
	ctx := logctx.With(t.Context(), slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))

	_, err := client.Analyze(ctx, filepath.Join(testDataDirectoryName, invoiceExampleFileName))

	require.NoError(t, err)
	assert.Contains(t, logs.String(), `level=WARN msg="HTTP request failed, retrying" method=POST`)
	assert.Contains(t, logs.String(), `error="HTTP status 503: busy"`)
}

func TestClient_retryAfterIsClamped(t *testing.T) {
	tests := []struct {
		retryAfter string
		want       time.Duration
	}{
		{retryAfter: "0", want: time.Second}, // the backoff
		{retryAfter: "1", want: time.Second}, // equal to the backoff
		{retryAfter: "3", want: 3 * time.Second},
		{retryAfter: "99999999999", want: maxRetryAfter},
	}
	for _, tt := range tests {
		t.Run(tt.retryAfter, func(t *testing.T) {
			fake := &fakeDIServer{
				t:              t,
				analyzeReplies: []fakeReply{{status: http.StatusTooManyRequests, retryAfter: tt.retryAfter}},
				pollReplies: []fakeReply{
					{status: http.StatusOK, body: testRunningBody, retryAfter: tt.retryAfter},
					{status: http.StatusOK, body: testSucceededBodyJSON},
				},
			}
			client := newTestClient(fake.start().URL)
			client.pollInterval, client.maxBackoff = time.Second, time.Second
			sleeps := recordSleeps(client)

			_, err := analyzeTestInvoice(t, client)

			require.NoError(t, err)
			require.Len(t, *sleeps, 2)
			assertDelayWithJitter(t, tt.want, (*sleeps)[0])
			assert.Equal(t, tt.want, (*sleeps)[1], "polling waits without jitter")
		})
	}
}
