package destinations_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/destinations"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// TestPropertiesAreEncodedOnce checks the request line as the server receives it.
func TestPropertiesAreEncodedOnce(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var requestURI string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestURI = r.RequestURI

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(server.Close)

	destination := destinations.NewJFrogDestination(destinations.JFrogConfig{
		URL: server.URL, User: "user", Password: "invented", DestPath: "repo",
	}, logger)

	uploaded, err := destination.Put(t.Context(), &core.Artifact{
		Name:     "my tool",
		Location: "https://example.test/dir/my%20tool",
		Metadata: map[string]string{"desc": "a b/c;d", "k;=": "1+1=2 100%"},
	}, bytes.NewReader([]byte("content")), false)
	require.NoError(t, err)

	const want = "/artifactory/repo/example.test/dir/my%20tool;desc=a%20b%2Fc%3Bd;k%3B%3D=1%2B1%3D2%20100%25"

	require.Equal(t, want, requestURI)
	require.Equal(t, server.URL+want, uploaded)
}
