package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/belegmanager"
	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/docintel"
)

const testFile = "a.pdf"

// fakeStore records the calls of the transactions it begins.
type fakeStore struct {
	// imported are the Belege FindImportedBeleg returns per file path.
	imported    map[string]*belegmanager.Beleg
	findErr     error
	beginErr    error
	linkErr     error
	commitErr   error
	createDelay time.Duration

	mu        sync.Mutex
	findCalls []string
	calls     []string
	nextID    uint32
	activeTxs atomic.Int32
	maxActive atomic.Int32
}

func (s *fakeStore) FindImportedBeleg(_ context.Context, filePath string) (*belegmanager.Beleg, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findCalls = append(s.findCalls, filePath)
	if s.findErr != nil {
		return nil, s.findErr
	}

	return s.imported[filePath], nil
}

func (s *fakeStore) Begin(context.Context) (Tx, error) { //nolint:ireturn // implements the Store seam
	s.record("Begin")
	if s.beginErr != nil {
		return nil, s.beginErr
	}
	active := s.activeTxs.Add(1)
	for {
		observedMax := s.maxActive.Load()
		if active <= observedMax || s.maxActive.CompareAndSwap(observedMax, active) {
			break
		}
	}

	return &fakeTx{store: s}, nil
}

func (s *fakeStore) record(call string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
}

func (s *fakeStore) recordedFindCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.findCalls...)
}

func (s *fakeStore) recordedCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

type fakeTx struct {
	store *fakeStore
	done  bool
}

func (tx *fakeTx) CreateOrUpdateBeleg(_ context.Context, filePath string, data belegmanager.BelegData) (*belegmanager.Beleg, error) {
	tx.store.record("CreateOrUpdateBeleg " + filePath + ": " + data.Name)
	time.Sleep(tx.store.createDelay)

	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	tx.store.nextID++
	return &belegmanager.Beleg{ID: tx.store.nextID, Name: data.Name}, nil
}

func (tx *fakeTx) LinkCategory(_ context.Context, categoryName string, _ *belegmanager.Beleg) error {
	tx.store.record("LinkCategory " + categoryName)
	if categoryName == "Vendor" {
		return tx.store.linkErr
	}
	return nil
}

func (tx *fakeTx) Commit() error {
	tx.store.record("Commit")
	if tx.store.commitErr != nil {
		return tx.store.commitErr
	}
	tx.end()
	return nil
}

func (tx *fakeTx) Rollback() error {
	if tx.done {
		return nil
	}
	tx.store.record("Rollback")
	tx.end()
	return nil
}

func (tx *fakeTx) end() {
	tx.done = true
	tx.store.activeTxs.Add(-1)
}

func invoiceResult(docTypes ...string) *docintel.AnalyzeResult {
	result := &docintel.AnalyzeResult{}
	for _, docType := range docTypes {
		result.Documents = append(result.Documents, docintel.Document{
			DocType: docType,
			Fields: map[string]docintel.Field{
				docintel.FieldVendorName:   {Content: "Vendor"},
				docintel.FieldCustomerName: {Content: "Customer\nStreet 1\n"},
				docintel.FieldInvoiceID:    {Content: "INV-1"},
			},
		})
	}

	return result
}

func staticAnalyzer(result *docintel.AnalyzeResult) analyzerFunc {
	return func(context.Context, string) (*docintel.AnalyzeResult, error) { return result, nil }
}

// countingAnalyzer returns result for every file and counts the calls.
func countingAnalyzer(result *docintel.AnalyzeResult, calls *atomic.Int32) analyzerFunc {
	return func(context.Context, string) (*docintel.AnalyzeResult, error) {
		calls.Add(1)
		return result, nil
	}
}

func TestImporter_Run_commitsOneTransactionPerDocument(t *testing.T) {
	store := &fakeStore{}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{"dir/../a.pdf"})

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.False(t, results[0].Skipped)
	assert.Equal(t, testFile, results[0].File, "the path is cleaned")
	assert.Equal(t, []string{testFile}, store.recordedFindCalls(), "the file is looked up before the analysis")
	assert.EqualValues(t, 1, results[0].Beleg.ID)
	assert.Equal(t, []string{
		"Begin",
		"CreateOrUpdateBeleg " + testFile + ": Invoice INV-1 from Vendor to Customer Street 1 ",
		"LinkCategory Customer, Street 1",
		"LinkCategory Vendor",
		"Commit",
	}, store.recordedCalls())
}

func TestImporter_Run_rollsBackOnError(t *testing.T) {
	linkErr := errors.New("category exists more than once")
	store := &fakeStore{linkErr: linkErr}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, linkErr)
	require.ErrorContains(t, results[0].Err, "failed to link vendor category")
	assert.Nil(t, results[0].Beleg)
	assert.NotNil(t, results[0].Document, "the analyzed document is kept for the import log")
	calls := store.recordedCalls()
	assert.Equal(t, "Rollback", calls[len(calls)-1])
	assert.NotContains(t, calls, "Commit")
}

func TestImporter_Run_rollsBackOnFailedCommit(t *testing.T) {
	commitErr := errors.New("disk full")
	store := &fakeStore{commitErr: commitErr}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{testFile})

	require.ErrorIs(t, results[0].Err, commitErr)
	calls := store.recordedCalls()
	assert.Equal(t, []string{"Commit", "Rollback"}, calls[len(calls)-2:])
}

func TestImporter_Run_beginFails(t *testing.T) {
	beginErr := errors.New("database is locked")
	store := &fakeStore{beginErr: beginErr}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{testFile})

	require.ErrorIs(t, results[0].Err, beginErr)
	assert.Equal(t, []string{"Begin"}, store.recordedCalls())
}

func TestImporter_Run_skipsNonInvoices(t *testing.T) {
	store := &fakeStore{}

	results := New(staticAnalyzer(invoiceResult("receipt", docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 2, "one result per document")
	require.ErrorIs(t, results[0].Err, ErrNotAnInvoice)
	require.ErrorContains(t, results[0].Err, `"receipt"`)
	require.NoError(t, results[1].Err)
	assert.Equal(t, 1, countCalls(store.recordedCalls(), "Begin"), "only the invoice is imported")
}

func TestImporter_Run_singleWriter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const fileCount = 4
		store := &fakeStore{createDelay: time.Second} // virtual time within the synctest bubble
		files := make([]string, fileCount)
		for i := range files {
			files[i] = fmt.Sprintf("invoice-%d.pdf", i)
		}

		results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, fileCount).Run(t.Context(), files)

		require.Len(t, results, fileCount)
		for _, result := range results {
			require.NoError(t, result.Err)
		}
		assert.EqualValues(t, 1, store.maxActive.Load(), "transactions must not overlap")
		assert.Equal(t, fileCount, countCalls(store.recordedCalls(), "Commit"))
	})
}

func countCalls(calls []string, call string) int {
	count := 0
	for _, c := range calls {
		if c == call {
			count++
		}
	}

	return count
}

func TestImporter_Run_importsOnlyTheFirstInvoiceOfAFile(t *testing.T) {
	store := &fakeStore{}

	results := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice, docintel.DocTypeInvoice)), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 2)
	require.NoError(t, results[0].Err)
	require.ErrorIs(t, results[1].Err, ErrMultipleInvoices)
	assert.Nil(t, results[1].Beleg)
	assert.Equal(t, 1, countCalls(store.recordedCalls(), "Begin"), "the second invoice must not overwrite the first")
}

func TestImporter_Run_reportsFilesWithoutDocument(t *testing.T) {
	store := &fakeStore{}

	results := New(staticAnalyzer(&docintel.AnalyzeResult{}), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 1, "the file must appear in the import log")
	assert.Equal(t, testFile, results[0].File)
	require.ErrorIs(t, results[0].Err, ErrNoDocument)
	assert.Empty(t, store.recordedCalls())
}

func TestImporter_Run_skipsCategoriesWithoutName(t *testing.T) {
	store := &fakeStore{}
	result := invoiceResult(docintel.DocTypeInvoice)
	delete(result.Documents[0].Fields, docintel.FieldCustomerName)

	results := New(staticAnalyzer(result), store, 1).Run(t.Context(), []string{testFile})

	require.NoError(t, results[0].Err)
	assert.Equal(t, 1, countCallsWithPrefix(store.recordedCalls(), "LinkCategory "), "only the vendor is linked")
	assert.Contains(t, store.recordedCalls(), "LinkCategory Vendor")
}

func countCallsWithPrefix(calls []string, prefix string) int {
	count := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			count++
		}
	}

	return count
}

func TestImporter_Run_skipsAlreadyImportedFile(t *testing.T) {
	importedBeleg := &belegmanager.Beleg{ID: 42, Name: "imported before"}
	store := &fakeStore{imported: map[string]*belegmanager.Beleg{testFile: importedBeleg}}
	var analyzeCalls atomic.Int32

	results := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1).Run(t.Context(), []string{testFile})

	require.Equal(t, []Result{{File: testFile, Beleg: importedBeleg, Skipped: true}}, results)
	assert.Zero(t, analyzeCalls.Load(), "an already imported file must not be analyzed again")
	assert.Empty(t, store.recordedCalls(), "no transaction for an already imported file")
}

func TestImporter_Run_lookupFailureFailsFile(t *testing.T) {
	findErr := errors.New("disk I/O error")
	store := &fakeStore{findErr: findErr}
	var analyzeCalls atomic.Int32

	results := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, findErr)
	assert.False(t, results[0].Skipped)
	assert.Nil(t, results[0].Beleg)
	assert.Zero(t, analyzeCalls.Load(), "a file must not be analyzed if the lookup failed")
	assert.Empty(t, store.recordedCalls())
}

func TestImporter_Run_lookupWaitsForTheDatabase(t *testing.T) {
	store := &fakeStore{}
	im := New(staticAnalyzer(invoiceResult(docintel.DocTypeInvoice)), store, 1)
	im.writeSem <- struct{}{} // another file holds the database
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	results := im.Run(ctx, []string{testFile})

	require.Len(t, results, 1)
	require.ErrorIs(t, results[0].Err, context.Canceled)
	assert.Empty(t, store.recordedFindCalls(), "the lookup must wait for the database")
}

func TestImporter_Run_notImportedFileIsAnalyzed(t *testing.T) {
	store := &fakeStore{imported: map[string]*belegmanager.Beleg{"other.pdf": {}}}
	var analyzeCalls atomic.Int32

	results := New(countingAnalyzer(invoiceResult(docintel.DocTypeInvoice), &analyzeCalls), store, 1).Run(t.Context(), []string{testFile})

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.False(t, results[0].Skipped)
	assert.EqualValues(t, 1, analyzeCalls.Load())
	assert.Equal(t, 1, countCalls(store.recordedCalls(), "Commit"))
}
