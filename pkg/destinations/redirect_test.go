package destinations_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/destinations"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// redirectPair returns a server that redirects every request to a second server
// on another port, and the Authorization headers each of the two received.
func redirectPair(t *testing.T) (string, func() (first, second []string)) {
	t.Helper()

	var (
		mu            sync.Mutex
		first, second []string
	)

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		second = append(second, r.Header.Get("Authorization"))

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "[]")
	}))
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		first = append(first, r.Header.Get("Authorization"))
		mu.Unlock()

		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(origin.Close)

	return origin.URL, func() ([]string, []string) {
		mu.Lock()
		defer mu.Unlock()

		return first, second
	}
}

func requireCredentialsStayed(t *testing.T, received func() ([]string, []string)) {
	t.Helper()

	first, second := received()
	require.Len(t, first, 1)
	require.NotEmpty(t, first[0])
	require.Equal(t, []string{""}, second)
}

func TestRedirectDoesNotCarryCredentials(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	artifact := &core.Artifact{Name: "tool", Location: "https://example.test/tool"}

	jfrog := func(url string) core.Destination {
		return destinations.NewJFrogDestination(destinations.JFrogConfig{
			URL: url, User: "user", Password: "invented", DestPath: "repo",
		}, logger)
	}

	t.Run("jfrog upload", func(t *testing.T) {
		url, received := redirectPair(t)

		_, err := jfrog(url).Put(t.Context(), artifact, bytes.NewReader([]byte("content")), false)
		require.NoError(t, err)
		requireCredentialsStayed(t, received)
	})

	t.Run("jfrog exists", func(t *testing.T) {
		url, received := redirectPair(t)

		_, err := jfrog(url).Exists(t.Context(), artifact, false)
		require.NoError(t, err)
		requireCredentialsStayed(t, received)
	})

	t.Run("cloudsmith exists", func(t *testing.T) {
		url, received := redirectPair(t)
		cloudsmith := destinations.NewCloudsmithDestination(destinations.CloudsmithConfig{
			URL: url, User: "user", Password: "invented", DestPath: "owner/repo",
		}, logger)

		_, err := cloudsmith.Exists(t.Context(), artifact, false)
		require.NoError(t, err)
		requireCredentialsStayed(t, received)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// The Cloudsmith upload address is fixed, so the only way to reach its redirect
// handling is through the default transport. Not parallel for that reason.
func TestCloudsmithUploadRedirectDoesNotCarryCredentials(t *testing.T) {
	original := http.DefaultTransport

	t.Cleanup(func() { http.DefaultTransport = original })

	var received []string

	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		received = append(received, req.Header.Get("Authorization"))
		resp := &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: http.NoBody, Request: req}

		if len(received) == 1 {
			resp.StatusCode = http.StatusTemporaryRedirect
			// net/http on its own would keep the header for a subdomain.
			resp.Header.Set("Location", "https://cdn.upload.cloudsmith.io/elsewhere")
		}

		return resp, nil
	})

	destination := destinations.NewCloudsmithDestination(destinations.CloudsmithConfig{
		User:     "invented",
		Password: "invented",
		DestPath: "owner/repo",
	}, logrus.New())

	_, err := destination.Put(t.Context(), &core.Artifact{Name: "file"}, strings.NewReader("content"), true)
	require.NoError(t, err)
	require.Len(t, received, 2)
	require.NotEmpty(t, received[0])
	require.Empty(t, received[1])
}

// TestUploadRedirectedToGetFails checks that a 200 for the replayed GET is not
// taken for a stored artifact.
func TestUploadRedirectedToGetFails(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				http.Redirect(w, r, "/login", status)
			}
		}))

		destination := destinations.NewJFrogDestination(destinations.JFrogConfig{
			URL: server.URL, User: "user", Password: "invented", DestPath: "repo",
		}, logger)

		_, err := destination.Put(t.Context(), &core.Artifact{Name: "tool", Location: "https://example.test/tool"},
			bytes.NewReader([]byte("content")), false)
		require.ErrorContains(t, err, "turns PUT into GET", status)
		server.Close()
	}
}
