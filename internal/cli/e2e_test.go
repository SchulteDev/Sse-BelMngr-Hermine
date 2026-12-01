package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager/bmtest"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const (
	e2eDIKey       = "e2e-test-key"
	e2eAnalyzePath = "/documentintelligence/documentModels/prebuilt-invoice:analyze"
	e2eResultsPath = "/documentintelligence/documentModels/prebuilt-invoice/analyzeResults/"
)

// diOutcome is how the fake Document Intelligence completes an analysis.
type diOutcome int

const (
	// diSucceeds reports the analysis as running once, then as succeeded with the result of di_result.json.
	diSucceeds diOutcome = iota
	// diFails reports the analysis as running once, then as failed.
	diFails
	// diPending reports the analysis as running forever.
	diPending
)

// fakeDocumentIntelligence implements the asynchronous analyze protocol of the Document Intelligence REST API
// as used by docintel.Client: POST analyze returns 202 with an Operation-Location, GET on it returns the status.
type fakeDocumentIntelligence struct {
	t *testing.T
	// succeededResponse is the body of a poll response for a succeeded analysis.
	succeededResponse []byte
	server            *httptest.Server

	mu      sync.Mutex
	outcome diOutcome
	// onPoll is called for every poll request, e.g. to cancel the run while the analysis is pending.
	onPoll          func()
	analyzeRequests int
	pollRequests    int
	// polls counts the poll requests per operation ID.
	polls map[string]int
}

func newFakeDocumentIntelligence(t *testing.T, succeededResponse []byte) *fakeDocumentIntelligence {
	t.Helper()

	fake := &fakeDocumentIntelligence{t: t, succeededResponse: succeededResponse, polls: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+e2eAnalyzePath, fake.handleAnalyze)
	mux.HandleFunc("GET "+e2eResultsPath+"{id}", fake.handlePoll)
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)

	return fake
}

// setOutcome sets how the following analyses complete and resets the request counters.
func (f *fakeDocumentIntelligence) setOutcome(outcome diOutcome, onPoll func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.outcome, f.onPoll = outcome, onPoll
	f.analyzeRequests, f.pollRequests = 0, 0
}

// requests returns the number of analyze and poll requests since the last setOutcome.
func (f *fakeDocumentIntelligence) requests() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.analyzeRequests, f.pollRequests
}

// checkCommonHeaders asserts what every request of the client must carry.
func (f *fakeDocumentIntelligence) checkCommonHeaders(r *http.Request) {
	assert.Equal(f.t, e2eDIKey, r.Header.Get("Ocp-Apim-Subscription-Key"), "%s %s", r.Method, r.URL)
	assert.Equal(f.t, docintel.APIVersion, r.URL.Query().Get("api-version"), "%s %s", r.Method, r.URL)
}

func (f *fakeDocumentIntelligence) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	f.checkCommonHeaders(r)
	assert.Equal(f.t, "application/octet-stream", r.Header.Get("Content-Type"))
	body, readErr := io.ReadAll(r.Body)
	assert.NoError(f.t, readErr)
	assert.NotEmpty(f.t, body, "the document must be uploaded as request body")

	f.mu.Lock()
	f.analyzeRequests++
	operationID := "op-" + strconv.Itoa(len(f.polls)+1)
	f.polls[operationID] = 0
	f.mu.Unlock()

	w.Header().Set("Operation-Location",
		f.server.URL+e2eResultsPath+operationID+"?api-version="+docintel.APIVersion)
	w.WriteHeader(http.StatusAccepted)
}

func (f *fakeDocumentIntelligence) handlePoll(w http.ResponseWriter, r *http.Request) {
	f.checkCommonHeaders(r)

	f.mu.Lock()
	operationID := r.PathValue("id")
	pollCount, known := f.polls[operationID]
	f.polls[operationID] = pollCount + 1
	f.pollRequests++
	outcome, onPoll := f.outcome, f.onPoll
	f.mu.Unlock()

	if !assert.True(f.t, known, "poll of unknown operation %s", operationID) {
		http.NotFound(w, r)
		return
	}
	if onPoll != nil {
		onPoll()
	}

	w.Header().Set("Content-Type", "application/json")
	switch {
	case pollCount == 0 || outcome == diPending:
		// Retry-After: 0 makes the client poll again at once instead of after its default interval.
		w.Header().Set("Retry-After", "0")
		_, _ = io.WriteString(w, `{"status":"running","createdDateTime":"2024-12-19T11:00:12Z"}`)
	case outcome == diFails:
		_, _ = io.WriteString(w, `{"status":"failed","error":{"code":"InvalidContent",`+
			`"message":"The file is corrupted or format is unsupported."}}`)
	default:
		_, _ = w.Write(f.succeededResponse)
	}
}

// e2eRun is the outcome of one run of the root command.
type e2eRun struct {
	exitCode int
	// logRows are the Status and Error columns of the rows of the CSV import log (other columns: TestWriteLog).
	logRows [][2]string
	// backups are the database backups written by the run.
	backups []string
	// output is what the run printed.
	output string
}

// runRootCommand runs the real root command for the files in importDir against the data directory dataDir and
// Document Intelligence at diEndpoint, and reads the CSV import log and the database backup the run wrote.
func runRootCommand(ctx context.Context, t *testing.T, importDir, dataDir, diEndpoint string) e2eRun {
	t.Helper()

	logPattern := filepath.Join(dataDir, "_import-log-*.csv")
	backupPattern := filepath.Join(dataDir, "BelegManager-schultedevbackup-*.db4")
	logsBefore, backupsBefore := glob(t, logPattern), glob(t, backupPattern)
	var out bytes.Buffer
	args := []string{
		"--" + flagFilesToImportGlob, filepath.Join(importDir, "*.png"),
		"--" + flagBelegManagerDataDir, dataDir,
		"--" + flagDIEndpoint, diEndpoint,
		"--" + flagConcurrency, "1",
		"--" + flagLogLevel + "=debug",
	}

	run := e2eRun{exitCode: Execute(ctx, BuildInfo{}, args, &out, &out), output: out.String()}
	t.Log("Output of the run:\n" + run.output)

	logFiles := newFiles(logsBefore, glob(t, logPattern))
	require.Len(t, logFiles, 1, "every run that found files writes a CSV import log")
	logContent, readErr := os.ReadFile(logFiles[0])
	require.NoError(t, readErr)
	rows, csvErr := csv.NewReader(bytes.NewReader(logContent)).ReadAll()
	require.NoError(t, csvErr)
	require.NotEmpty(t, rows)
	status, errorColumn := slices.Index(rows[0], "Status"), slices.Index(rows[0], "Error")
	require.NotEqual(t, -1, status)
	require.NotEqual(t, -1, errorColumn)
	for _, row := range rows[1:] {
		run.logRows = append(run.logRows, [2]string{row[status], row[errorColumn]})
	}
	run.backups = newFiles(backupsBefore, glob(t, backupPattern))

	return run
}

func glob(t *testing.T, pattern string) []string {
	t.Helper()

	matches, err := filepath.Glob(pattern)
	require.NoError(t, err)

	return matches
}

// newFiles returns the files of after that are not in before.
func newFiles(before, after []string) []string {
	return slices.DeleteFunc(after, func(file string) bool { return slices.Contains(before, file) })
}

func dumpTables(t *testing.T, dataDir string) map[string][]map[string]any {
	t.Helper()

	return bmtest.DumpBmDocTables(t, bmtest.OpenDB(t, dataDir))
}

// dataDirFiles returns the names of the files in dataDir without the backups and CSV import logs every run adds.
func dataDirFiles(t *testing.T, dataDir string) []string {
	t.Helper()

	return slices.DeleteFunc(bmtest.DataDirFiles(t, dataDir), func(name string) bool {
		return strings.HasPrefix(name, "_import-log-") || strings.HasPrefix(name, "BelegManager-schultedevbackup-")
	})
}

// e2eFixtures are the test data files of the end-to-end test.
type e2eFixtures struct {
	// invoice is an example invoice image.
	invoice string
	// diResult is the poll response of a succeeded analysis of invoice.
	diResult []byte
}

// readE2EFixtures reads the fixtures; it must be called before the test changes the working directory.
func readE2EFixtures(t *testing.T) e2eFixtures {
	t.Helper()

	invoice, invoiceErr := os.ReadFile(filepath.Join("..", "docintel", "testdata", "Azure DI example english invoice.png"))
	require.NoError(t, invoiceErr)
	diResult, diResultErr := os.ReadFile(filepath.Join("..", "docintel", "testdata", "di_result.json"))
	require.NoError(t, diResultErr)

	return e2eFixtures{invoice: string(invoice), diResult: diResult}
}

// Test_e2e runs whole imports with the real root command against a fake Document Intelligence and a copy of the
// empty BelegManager database. The subtests build on each other and run in order.
func Test_e2e(t *testing.T) {
	fixtures := readE2EFixtures(t)
	dataDir := isolateEnvironment(t)
	bmtest.CopyEmptyDatabase(t, dataDir)
	t.Setenv("DI_KEY", e2eDIKey) // the key comes from the environment, the other options from flags
	fakeDI := newFakeDocumentIntelligence(t, fixtures.diResult)
	invoiceDir := filepath.Dir(bmtest.WriteFile(t, t.TempDir(), "invoice.png", fixtures.invoice))
	emptyDump := dumpTables(t, dataDir)

	// Expected values, derived from internal/docintel/testdata/di_result.json: the invoice has exactly one item,
	// so the name is "<item description, newlines as spaces, truncated to 40 runes> from <vendor> to <customer>".
	const (
		wantName    = "MICROSOFT AND CONTONSO PARTNERSHIP PR... from CONTOSO to MICROSOFT"
		wantNumber  = "654123"     // InvoiceId
		wantDate    = "2023-01-15" // InvoiceDate.valueDate
		wantAmount  = 118368.0     // InvoiceTotal.valueCurrency.amount
		wantVAT     = 20.0         // the single TaxDetails item has Rate "20%"
		wantComment = "- MICROSOFT AND CONTONSO PARTNERSHIP PROMOTION VIDEO PO 99881234" +
			"\n\nInvoiceTotal confidence: 0.95"
		wantVendor   = "CONTOSO"   // VendorName
		wantCustomer = "MICROSOFT" // CustomerName
	)
	var importedBelegID uint32

	ok := t.Run("first run imports the invoice", func(t *testing.T) {
		fakeDI.setOutcome(diSucceeds, nil)

		run := runRootCommand(t.Context(), t, invoiceDir, dataDir, fakeDI.server.URL)

		assert.Equal(t, exitOK, run.exitCode)
		assert.NotContains(t, run.output, "level=WARN", "a successful run warns about nothing")
		assert.Contains(t, run.output, `msg="Wrote CSV import log"`)
		analyzeRequests, pollRequests := fakeDI.requests()
		assert.Equal(t, 1, analyzeRequests)
		assert.Equal(t, 2, pollRequests, "polled while running and once succeeded")
		assert.Len(t, run.backups, 1)
		copied, copyErr := os.ReadFile(filepath.Join(dataDir, "invoice.png"))
		require.NoError(t, copyErr, "the file is copied into the data directory")
		assert.Equal(t, fixtures.invoice, string(copied))

		db := bmtest.OpenDB(t, dataDir)
		var belege []belegmanager.Beleg
		require.NoError(t, db.SelectContext(t.Context(), &belege, "SELECT * FROM BmDoc_Beleg"))
		require.Len(t, belege, len(emptyDump["BmDoc_Beleg"])+1)
		beleg := belege[len(belege)-1]
		importedBelegID = beleg.ID
		assert.Equal(t, wantName, beleg.Name)
		assert.Equal(t, new(wantNumber), beleg.Number)
		assert.Equal(t, new(wantDate), beleg.BelegDate)
		assert.Equal(t, new(wantAmount), beleg.Amount)
		assert.Equal(t, new(wantVAT), beleg.VAT)
		assert.Equal(t, new(wantComment), beleg.Comment)
		assert.Equal(t, new(uint8(0)), beleg.Netto, "gross amount")
		assert.False(t, beleg.IsDeleted())
		assert.Regexp(t, `^\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\}$`, beleg.UUID)

		var asset belegmanager.Asset
		require.NoError(t, db.GetContext(t.Context(), &asset, "SELECT * FROM BmDoc_Asset WHERE name = ?", "invoice.png"))
		assert.Equal(t, new("invoice.png"), asset.InternalPath)
		var vendor, customer belegmanager.Category
		require.NoError(t, db.GetContext(t.Context(), &vendor, "SELECT * FROM BmDoc_Kategorie WHERE name = ?", wantVendor))
		require.NoError(t, db.GetContext(t.Context(), &customer, "SELECT * FROM BmDoc_Kategorie WHERE name = ?", wantCustomer))
		var linkSources []string
		require.NoError(t, db.SelectContext(t.Context(), &linkSources,
			"SELECT sourceUuid FROM BmDoc_LinkTable WHERE targetUuid = ? ORDER BY sourceUuid", beleg.UUID))
		wantSources := []string{asset.UUID, vendor.UUID, customer.UUID}
		slices.Sort(wantSources)
		assert.Equal(t, wantSources, linkSources, "the Beleg is linked to the asset and both categories")

		assert.Equal(t, [][2]string{{"imported", ""}}, run.logRows)
	})
	require.True(t, ok, "the following runs build on the first one")

	ok = t.Run("second run skips the imported file", func(t *testing.T) {
		_, execErr := bmtest.OpenDB(t, dataDir).ExecContext(t.Context(),
			"UPDATE BmDoc_Beleg SET comment = 'edited in BelegManager' WHERE id = ?", importedBelegID)
		require.NoError(t, execErr)
		before := dumpTables(t, dataDir)
		filesBefore := dataDirFiles(t, dataDir)
		fakeDI.setOutcome(diSucceeds, nil)

		run := runRootCommand(t.Context(), t, invoiceDir, dataDir, fakeDI.server.URL)

		assert.Equal(t, exitOK, run.exitCode)
		analyzeRequests, pollRequests := fakeDI.requests()
		assert.Zero(t, analyzeRequests, "an imported file is not analyzed again")
		assert.Zero(t, pollRequests)
		assert.Len(t, run.backups, 1)
		assert.Equal(t, before, dumpTables(t, dataDir), "the database is unchanged, including the manual edit")
		assert.Equal(t, filesBefore, dataDirFiles(t, dataDir))
		assert.Equal(t, [][2]string{{"skipped", ""}}, run.logRows)
	})
	require.True(t, ok)

	t.Run("failed analysis fails the run", func(t *testing.T) {
		importDir := filepath.Dir(bmtest.WriteFile(t, t.TempDir(), "unreadable.png", fixtures.invoice))
		before := dumpTables(t, dataDir)
		filesBefore := dataDirFiles(t, dataDir)
		fakeDI.setOutcome(diFails, nil)

		run := runRootCommand(t.Context(), t, importDir, dataDir, fakeDI.server.URL)

		assert.Equal(t, exitImportFailures, run.exitCode)
		assert.Contains(t, run.output, "Error: import incomplete: 1 of 1 documents failed")
		analyzeRequests, _ := fakeDI.requests()
		assert.Equal(t, 1, analyzeRequests)
		assert.Len(t, run.backups, 1)
		assert.Equal(t, before, dumpTables(t, dataDir), "nothing is written for the failed file")
		assert.Equal(t, filesBefore, dataDirFiles(t, dataDir), "the failed file is not left in the data directory")
		require.Len(t, run.logRows, 1)
		assert.Equal(t, "failed", run.logRows[0][0])
		assert.Contains(t, run.logRows[0][1], "document analysis failed")
		assert.Contains(t, run.logRows[0][1], "InvalidContent")
	})

	t.Run("interrupted run writes nothing", func(t *testing.T) {
		importDir := filepath.Dir(bmtest.WriteFile(t, t.TempDir(), "interrupted.png", fixtures.invoice))
		before := dumpTables(t, dataDir)
		filesBefore := dataDirFiles(t, dataDir)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		fakeDI.setOutcome(diPending, cancel) // Ctrl-C while the analysis is pending

		run := runRootCommand(ctx, t, importDir, dataDir, fakeDI.server.URL)

		assert.Equal(t, exitError, run.exitCode)
		analyzeRequests, pollRequests := fakeDI.requests()
		assert.Equal(t, 1, analyzeRequests)
		assert.Positive(t, pollRequests)
		assert.Len(t, run.backups, 1)
		assert.Equal(t, before, dumpTables(t, dataDir), "nothing is written for the interrupted file")
		assert.Equal(t, filesBefore, dataDirFiles(t, dataDir))
		require.Len(t, run.logRows, 1, "the CSV import log is written despite the interruption")
		assert.Equal(t, "failed", run.logRows[0][0])
		assert.Contains(t, run.logRows[0][1], context.Canceled.Error())
	})

	assert.Len(t, dumpTables(t, dataDir)["BmDoc_Beleg"], len(emptyDump["BmDoc_Beleg"])+1,
		"only the first run created a Beleg")
}
