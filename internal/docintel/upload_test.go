package docintel

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClient_slowUploadIsNotCutOff uploads a file that the fake server reads slowly, far longer than
// responseHeaderTimeout, in fake time: as long as the upload progresses, no timeout but --di-timeout applies.
func TestClient_slowUploadIsNotCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const chunk, readDelay = 4096, 10 * time.Second
		invoice := bytes.Repeat([]byte("x"), 16*chunk)
		filePath := filepath.Join(t.TempDir(), "invoice.pdf")
		require.NoError(t, os.WriteFile(filePath, invoice, 0o600))
		srvConn, cliConn := net.Pipe()
		client := New(Config{Endpoint: "http://di.example", Key: testDIKey, Timeout: time.Hour})
		transport, isTransport := client.hc.Transport.(*http.Transport)
		require.True(t, isTransport)
		transport = transport.Clone()
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return cliConn, nil }
		client.hc.Transport = transport
		type served struct {
			bodyBytes int
			err       error
		}
		done := make(chan served, 1)
		go func() {
			bodyBytes, err := serveSlowly(srvConn, chunk, readDelay)
			done <- served{bodyBytes, err}
		}()
		start := time.Now()

		result, err := client.Analyze(t.Context(), filePath)

		require.NoError(t, err)
		require.NotNil(t, result)
		server := <-done
		require.NoError(t, server.err)
		assert.Equal(t, len(invoice), server.bodyBytes)
		assert.Greater(t, time.Since(start), 4*responseHeaderTimeout, "the upload took long (in fake time)")
		transport.CloseIdleConnections()
	})
}

// serveSlowly answers one analyze request on conn, reading its body in chunks with a delay before each, and one
// polling request with a succeeded analysis. It returns the number of body bytes read and closes conn.
func serveSlowly(conn net.Conn, chunk int, readDelay time.Duration) (int, error) {
	reader := bufio.NewReader(conn)
	bodyBytes, err := readSlowly(reader, chunk, readDelay)
	if err == nil {
		_, err = fmt.Fprintf(conn, "HTTP/1.1 202 Accepted\r\nOperation-Location: http://di.example%s\r\nContent-Length: 0\r\n\r\n", testOperationPath)
	}
	if err == nil {
		_, err = http.ReadRequest(reader)
	}
	if err == nil {
		_, err = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(testSucceededBodyJSON), testSucceededBodyJSON)
	}

	return bodyBytes, errors.Join(err, conn.Close())
}

// readSlowly reads a request from reader and its body in chunks with a delay before each, and returns the number
// of body bytes.
func readSlowly(reader *bufio.Reader, chunk int, readDelay time.Duration) (int, error) {
	request, err := http.ReadRequest(reader)
	if err != nil {
		return 0, err
	}
	total := 0
	for buf := make([]byte, chunk); ; {
		time.Sleep(readDelay)
		n, readErr := request.Body.Read(buf)
		total += n
		if errors.Is(readErr, io.EOF) {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}
