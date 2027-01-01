package mirror_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/destinations"
	"github.com/albertocavalcante/garf/pkg/mirror"
	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// TestMirrorDestinationOption covers a named, an unknown and no destination.
func TestMirrorDestinationOption(t *testing.T) {
	var requests, uploads atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		if r.Method == http.MethodPut {
			uploads.Add(1)
			w.WriteHeader(http.StatusCreated)

			return
		}

		_, _ = io.WriteString(w, "content")
	}))
	t.Cleanup(server.Close)

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	m := mirror.NewDefaultMirror(logger)
	source := sources.NewGenericSource(logger)

	t.Cleanup(func() { require.NoError(t, source.Close()) })

	require.NoError(t, m.AddSource("generic", source))

	for _, name := range []string{"staging", "prod"} {
		require.NoError(t, m.AddDestination(name, destinations.NewJFrogDestination(destinations.JFrogConfig{
			URL: server.URL, User: "user", Password: "invented", DestPath: name,
		}, logger)))
	}

	run := func(destination string) error {
		results := m.Mirror(t.Context(), []*core.Artifact{{Name: "tool", Location: server.URL + "/tool"}},
			&core.MirrorOptions{Destination: destination})

		return (<-results).Error
	}

	require.ErrorContains(t, run("missing"), "destination missing not found")
	require.Zero(t, requests.Load())

	require.NoError(t, run("prod"))
	require.Equal(t, int32(1), uploads.Load())

	require.NoError(t, run(""))
	require.Equal(t, int32(3), uploads.Load())
}
