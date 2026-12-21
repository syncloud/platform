package connection

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func failingServer(failures int32) (*httptest.Server, *atomic.Int32) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	return server, &requests
}

func TestInternet_Check_RetriesUntilReachable(t *testing.T) {
	server, requests := failingServer(2)
	defer server.Close()
	internet := &Internet{url: server.URL, client: server.Client(), attempts: 3, delay: time.Millisecond}

	assert.NoError(t, internet.Check())
	assert.Equal(t, int32(3), requests.Load())
}

func TestInternet_Check_FailsAfterLastAttempt(t *testing.T) {
	server, requests := failingServer(5)
	defer server.Close()
	internet := &Internet{url: server.URL, client: server.Client(), attempts: 3, delay: time.Millisecond}

	err := internet.Check()
	assert.EqualError(t, err, "internet check, response status_code: 503")
	assert.Equal(t, int32(3), requests.Load())
}

func TestInternet_Check_RetriesUnreachableUrl(t *testing.T) {
	server, _ := failingServer(0)
	url := server.URL
	server.Close()
	internet := &Internet{url: url, client: &http.Client{Timeout: time.Second}, attempts: 2, delay: time.Millisecond}

	err := internet.Check()
	assert.ErrorContains(t, err, "is not reachable")
}
