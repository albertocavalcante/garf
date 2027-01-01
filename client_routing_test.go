package garf_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// recordingServer serves release assets and records every upload it receives.
type recordingServer struct {
	*httptest.Server

	mu   sync.Mutex
	puts []string
}

func newRecordingServer(t *testing.T) *recordingServer {
	t.Helper()

	s := &recordingServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			_, _ = io.WriteString(w, "content")

			return
		}

		_, _ = io.Copy(io.Discard, r.Body)

		s.mu.Lock()
		s.puts = append(s.puts, r.URL.Path)
		s.mu.Unlock()

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(s.Close)

	return s
}

func (s *recordingServer) uploads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.puts)
}

func (s *recordingServer) client(t *testing.T) *garf.Client {
	t.Helper()

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	client, err := garf.NewClient(garf.Config{
		RegistryURL:      s.URL + "/artifactory",
		RegistryUser:     "testuser",
		RegistryPassword: "testpass",
		Logger:           logger,
	})
	require.NoError(t, err)

	return client
}

// TestClientMirrorUploadsOnlyToRequestedDestination reuses one client for two repositories.
func TestClientMirrorUploadsOnlyToRequestedDestination(t *testing.T) {
	// The loopback server counts as GitHub, so a real token must not reach it.
	t.Setenv("GITHUB_TOKEN", "")

	server := newRecordingServer(t)
	client := server.client(t)

	want := make([]string, 0, 3)

	for _, step := range []struct{ file, repo string }{
		{"a.bin", "staging"},
		{"b.bin", "prod"},
		{"c.bin", "staging"},
	} {
		result, err := client.Mirror(t.Context(), garf.MirrorRequest{
			Source:      server.URL + "/o/r/releases/download/v1/" + step.file,
			Destination: step.repo,
		})
		require.NoError(t, err)
		require.NoError(t, result.Error)

		path := "/artifactory/" + step.repo + "/github.com/o/r/v1/" + step.file
		require.Equal(t, server.URL+path, result.DestinationPath)

		want = append(want, path)
		require.Equal(t, want, server.uploads())
	}
}

// TestClientMirrorConcurrentFirstUse checks that requests racing to create a destination all find it.
func TestClientMirrorConcurrentFirstUse(t *testing.T) {
	// The loopback server counts as GitHub, so a real token must not reach it.
	t.Setenv("GITHUB_TOKEN", "")

	server := newRecordingServer(t)
	client := server.client(t)

	const requests = 16

	var wg sync.WaitGroup

	errs := make([]error, requests)

	for i := range requests {
		wg.Add(1)

		go func() {
			defer wg.Done()

			result, err := client.Mirror(t.Context(), garf.MirrorRequest{
				Source:      fmt.Sprintf("%s/o/r/releases/download/v1/%d.bin", server.URL, i),
				Destination: fmt.Sprintf("repo-%d", i%2),
			})
			if err == nil {
				err = result.Error
			}

			errs[i] = err
		}()
	}

	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	require.Len(t, server.uploads(), requests)
}
