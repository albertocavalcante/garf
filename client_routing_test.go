package garf_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// newIPv6Server serves on [::1], which unlike 127.0.0.1 does not count as GitHub.
func newIPv6Server(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	}

	server := httptest.NewUnstartedServer(handler)
	require.NoError(t, server.Listener.Close())
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return server
}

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

// sourceLog records which source started each download, by the message it logs.
type sourceLog struct {
	mu      sync.Mutex
	sources []string
}

func (l *sourceLog) Levels() []logrus.Level { return logrus.AllLevels }

func (l *sourceLog) Fire(entry *logrus.Entry) error {
	if source, ok := entry.Data["source"].(string); ok && strings.HasSuffix(entry.Message, "artifact download") &&
		strings.HasPrefix(entry.Message, "Starting") {
		l.mu.Lock()
		defer l.mu.Unlock()

		l.sources = append(l.sources, source)
	}

	return nil
}

// TestClientMirrorUsesSourceMatchingURL repeats the mirror with fresh clients,
// because picking the source from a map would only sometimes be wrong.
func TestClientMirrorUsesSourceMatchingURL(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")

	generic := newIPv6Server(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "content")
	})
	registry := newRecordingServer(t)

	for range 30 {
		client := registry.client(t)
		log := &sourceLog{}
		client.Config.Logger.AddHook(log)

		// The recording server is on 127.0.0.1, which counts as GitHub.
		sources := []string{generic.URL + "/files/tool.bin", registry.URL + "/o/r/releases/download/v1/tool.bin"}
		for _, source := range sources {
			result, err := client.Mirror(t.Context(), garf.MirrorRequest{Source: source, Destination: "repo"})
			require.NoError(t, err)
			require.NoError(t, result.Error)
		}

		require.Equal(t, []string{"generic", "github"}, log.sources)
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

// SourcePathStrip shapes the destination path only, so it must not choose the source.
func TestClientMirrorSourceIgnoresPathStrip(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")

	generic := newIPv6Server(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "content")
	})
	registry := newRecordingServer(t)
	client := registry.client(t)
	log := &sourceLog{}
	client.Config.Logger.AddHook(log)

	for _, tc := range []struct{ source, strip string }{
		// A generic URL that looks like a GitHub one once stripped.
		{generic.URL + "/staging/github.com/o/r/tool.bin", strings.TrimPrefix(generic.URL, "http://") + "/staging/"},
		// A GitHub URL that no longer looks like one once stripped.
		{registry.URL + "/o/r/releases/download/v1/tool.bin", strings.TrimPrefix(registry.URL, "http://") + "/"},
	} {
		result, err := client.Mirror(t.Context(), garf.MirrorRequest{
			Source: tc.source, Destination: "repo", SourcePathStrip: tc.strip,
		})
		require.NoError(t, err)
		require.NoError(t, result.Error)
	}

	require.Equal(t, []string{"generic", "github"}, log.sources)
}
