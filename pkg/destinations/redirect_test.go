package destinations_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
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
