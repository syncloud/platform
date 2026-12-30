package snap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

type InstalledVersionStub struct {
	versions []string
	index    int
	err      error
}

func (s *InstalledVersionStub) InstalledVersion() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	v := s.versions[s.index]
	if s.index < len(s.versions)-1 {
		s.index++
	}
	return v, nil
}

func newSnapd(version InstalledVersionProvider) *Snapd {
	s := NewSnapd(version, nil, zap.NewNop())
	s.sleep = func(time.Duration) {}
	return s
}

func TestSnapdPruneKeepsTwoNewest(t *testing.T) {
	dir := t.TempDir()
	base := time.Now()
	for idx, name := range []string{"snapd-1-amd64.tar.gz", "snapd-2-amd64.tar.gz", "snapd-3-amd64.tar.gz", "snapd-4-amd64.tar.gz"} {
		path := filepath.Join(dir, name)
		assert.NoError(t, os.WriteFile(path, []byte("x"), 0644))
		assert.NoError(t, os.Chtimes(path, base, base.Add(time.Duration(idx)*time.Hour)))
	}

	newSnapd(&InstalledVersionStub{}).prune(dir, 2)

	left, err := filepath.Glob(filepath.Join(dir, "snapd-*.tar.gz"))
	assert.NoError(t, err)
	names := []string{}
	for _, l := range left {
		names = append(names, filepath.Base(l))
	}
	assert.ElementsMatch(t, []string{"snapd-3-amd64.tar.gz", "snapd-4-amd64.tar.gz"}, names)
}

func TestSnapdVerifySucceedsWhenVersionMatches(t *testing.T) {
	err := newSnapd(&InstalledVersionStub{versions: []string{"660"}}).verify("660")
	assert.NoError(t, err)
}

func TestSnapdVerifyRetriesUntilVersionMatches(t *testing.T) {
	err := newSnapd(&InstalledVersionStub{versions: []string{"659", "659", "660"}}).verify("660")
	assert.NoError(t, err)
}

func TestSnapdVerifyFailsWhenVersionNeverMatches(t *testing.T) {
	err := newSnapd(&InstalledVersionStub{versions: []string{"659"}}).verify("660")
	assert.Error(t, err)
}

func TestSnapdVerifyFailsOnError(t *testing.T) {
	err := newSnapd(&InstalledVersionStub{err: fmt.Errorf("snapd down")}).verify("660")
	assert.Error(t, err)
}

func newDownloadSnapd() *Snapd {
	s := NewSnapd(&InstalledVersionStub{}, retryablehttp.NewClient().StandardClient(), zap.NewNop())
	s.stallTimeout = 100 * time.Millisecond
	return s
}

func downloadWithin(t *testing.T, s *Snapd, url, dst string) error {
	done := make(chan error, 1)
	go func() { done <- s.download(url, dst) }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("download did not finish")
		return nil
	}
}

func TestSnapdDownloadFailsWhenServerStallsInBody(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	err := downloadWithin(t, newDownloadSnapd(), server.URL, filepath.Join(t.TempDir(), "snapd.tar.gz"))
	assert.ErrorContains(t, err, "download stalled")
}

func TestSnapdDownloadFailsWhenServerSendsNoResponse(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	err := downloadWithin(t, newDownloadSnapd(), server.URL, filepath.Join(t.TempDir(), "snapd.tar.gz"))
	assert.ErrorContains(t, err, "download stalled")
}

func TestSnapdDownloadKeepsGoingWhileDataArrives(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		for chunk := 0; chunk < 15; chunk++ {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
		}
	}))
	defer server.Close()
	timer := &StallTimerStub{}
	s := newDownloadSnapd()
	s.afterFunc = func(time.Duration, func()) StallTimer { return timer }
	dst := filepath.Join(t.TempDir(), "snapd.tar.gz")

	err := downloadWithin(t, s, server.URL, dst)

	assert.NoError(t, err)
	content, err := os.ReadFile(dst)
	assert.NoError(t, err)
	assert.Equal(t, "xxxxxxxxxxxxxxx", string(content))
	resets := timer.Resets()
	assert.NotEmpty(t, resets)
	for _, reset := range resets {
		assert.Equal(t, s.stallTimeout, reset)
	}
}

func TestSnapdDownloadFailsOnBadStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	err := downloadWithin(t, newDownloadSnapd(), server.URL, filepath.Join(t.TempDir(), "snapd.tar.gz"))
	assert.ErrorContains(t, err, "404")
}
