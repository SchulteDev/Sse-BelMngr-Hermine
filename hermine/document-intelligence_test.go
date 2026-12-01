package hermine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDIKey             = "test-key"
	testOperationPath     = "/documentintelligence/documentModels/prebuilt-invoice/analyzeResults/test-result-id"
	testAnalyzePath       = "/documentintelligence/documentModels/prebuilt-invoice:analyze"
	testRunningBody       = `{"status":"running"}`
	testSucceededBodyJSON = `{"status":"succeeded","analyzeResult":{"apiVersion":"2024-11-30","documents":[{"docType":"invoice"}]}}`
)

func Test_enqueueAnalysisAndWaitForCompletion(t *testing.T) {
	diEndpoint := os.Getenv("DI_ENDPOINT")
	diKey := os.Getenv("DI_KEY")
	if diEndpoint == "" || diKey == "" {
		t.Skip("Skipping test because DI_ENDPOINT and/or DI_KEY is not set")
	}

	testLogger, _ := newDebuggingNullLogger(t)
	testLoggerEntry := testLogger.WithField("test", t.Name())

	client := newDIClient(DIConfig{Endpoint: diEndpoint, Key: diKey, Timeout: 5 * time.Minute})
	invoiceFilePath := filepath.Join("testdata", invoiceExampleFileName)
	diAr, analysisErr := client.enqueueAnalysisAndWaitForCompletion(t.Context(), testLoggerEntry, invoiceFilePath)

	require.NoError(t, analysisErr)
	require.NotNil(t, diAr)
	assert.Len(t, diAr.Documents, 1)
	assert.NotEmpty(t, diAr.Content)
}

// fakeDIServer answers analyze requests with 202 and polling requests with the next of pollResponses.
type fakeDIServer struct {
	t              *testing.T
	analyzeReplies []fakeReply
	pollReplies    []fakeReply

	mu              sync.Mutex
	analyzeRequests int
	pollRequests    int
}

type fakeReply struct {
	status     int
	body       string
	retryAfter string
}

// requestCounts returns the number of analyze and polling requests received so far.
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
			w.Header().Set("Operation-Location", "http://"+r.Host+testOperationPath+"?api-version="+diAPIVersion)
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

// newTestDIClient returns a client with short delays, suitable for tests against an httptest.Server.
func newTestDIClient(endpoint string) *diClient {
	client := newDIClient(DIConfig{Endpoint: endpoint, Key: testDIKey, Timeout: 5 * time.Second})
	client.pollInterval = time.Millisecond
	client.maxBackoff = 5 * time.Millisecond

	return client
}

// recordSleeps replaces the client's sleep by an immediately returning one that records the requested delays.
func recordSleeps(client *diClient) *[]time.Duration {
	var sleeps []time.Duration
	client.sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return ctx.Err()
	}

	return &sleeps
}

func analyzeTestInvoice(t *testing.T, client *diClient) (*diAnalyzeResult, error) {
	t.Helper()

	testLogger, _ := newDebuggingNullLogger(t)
	invoiceFilePath := filepath.Join(testDataDirectoryName, invoiceExampleFileName)

	return client.enqueueAnalysisAndWaitForCompletion(t.Context(), testLogger.WithField("test", t.Name()), invoiceFilePath)
}

func Test_diClient_succeedsAfterRunning(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
		{status: http.StatusOK, body: `{"status":"notStarted"}`},
		{status: http.StatusOK, body: testRunningBody},
		{status: http.StatusOK, body: testSucceededBodyJSON},
	}}
	client := newTestDIClient(fake.start().URL)
	sleeps := recordSleeps(client)

	result, err := analyzeTestInvoice(t, client)

	require.NoError(t, err)
	require.Len(t, result.Documents, 1)
	assert.Equal(t, documentTypeInvoice, result.Documents[0].DocType)
	_, pollRequests := fake.requestCounts()
	assert.Equal(t, 3, pollRequests)
	assert.Equal(t, []time.Duration{client.pollInterval, client.pollInterval}, *sleeps)
}

func Test_diClient_failedStatusIsTerminal(t *testing.T) {
	for _, status := range []string{diStatusFailed, diStatusCanceled} {
		t.Run(status, func(t *testing.T) {
			fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
				{status: http.StatusOK, body: testRunningBody},
				{status: http.StatusOK, body: `{"status":"` + status + `","error":{"code":"InvalidRequest","message":"Invalid request.","innererror":{"code":"InvalidContent","message":"The file is corrupted or format is unsupported."}}}`},
				{status: http.StatusOK, body: testSucceededBodyJSON},
			}}
			client := newTestDIClient(fake.start().URL)

			result, err := analyzeTestInvoice(t, client)

			require.ErrorIs(t, err, errDIAnalysisFailed)
			assert.Nil(t, result)
			require.ErrorContains(t, err, "InvalidRequest")
			require.ErrorContains(t, err, "The file is corrupted or format is unsupported.")
			_, pollRequests := fake.requestCounts()
			assert.Equal(t, 2, pollRequests, "polling must stop at status %s", status)
		})
	}
}

func Test_diClient_honorsRetryAfterOn429(t *testing.T) {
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
	client := newTestDIClient(fake.start().URL)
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

func Test_diClient_nonRetryableStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			fake := &fakeDIServer{t: t, pollReplies: []fakeReply{
				{status: status, body: `{"error":{"code":"` + http.StatusText(status) + `"}}`},
				{status: http.StatusOK, body: testSucceededBodyJSON},
			}}
			client := newTestDIClient(fake.start().URL)

			result, err := analyzeTestInvoice(t, client)

			var httpErr *diHTTPError
			require.ErrorAs(t, err, &httpErr)
			assert.Equal(t, status, httpErr.statusCode)
			assert.Nil(t, result)
			_, pollRequests := fake.requestCounts()
			assert.Equal(t, 1, pollRequests, "polling must stop at HTTP status %d", status)
		})
	}
}

func Test_diClient_analyzeRequestUnauthorized(t *testing.T) {
	fake := &fakeDIServer{t: t, analyzeReplies: []fakeReply{{status: http.StatusUnauthorized}}}
	client := newTestDIClient(fake.start().URL)

	_, err := analyzeTestInvoice(t, client)

	var httpErr *diHTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusUnauthorized, httpErr.statusCode)
	analyzeRequests, pollRequests := fake.requestCounts()
	assert.Equal(t, 1, analyzeRequests)
	assert.Equal(t, 0, pollRequests)
}

func Test_diClient_deadlineExceeded(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testRunningBody}}}
	client := newTestDIClient(fake.start().URL)
	client.timeout = 50 * time.Millisecond

	start := time.Now()
	result, err := analyzeTestInvoice(t, client)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, result)
	require.ErrorContains(t, err, "did not complete within 50ms")
	assert.Less(t, time.Since(start), 2*time.Second)
}

func Test_diClient_canceledContext(t *testing.T) {
	fake := &fakeDIServer{t: t, pollReplies: []fakeReply{{status: http.StatusOK, body: testRunningBody}}}
	client := newTestDIClient(fake.start().URL)
	testLogger, _ := newDebuggingNullLogger(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := client.enqueueAnalysisAndWaitForCompletion(ctx, testLogger.WithField("test", t.Name()), filepath.Join(testDataDirectoryName, invoiceExampleFileName))

	require.ErrorIs(t, err, context.Canceled)
}

func Test_diClient_backoff(t *testing.T) {
	client := newDIClient(DIConfig{})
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
	assert.LessOrEqual(t, actual, expected+expected/diJitterFractionDivisor)
}
