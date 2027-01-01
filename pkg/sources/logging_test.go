package sources_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestDebugLogHidesAuthorization(t *testing.T) {
	var got string

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
	}))
	t.Cleanup(server.Close)

	var log bytes.Buffer

	logger := logrus.New()
	logger.SetOutput(&log)
	logger.SetLevel(logrus.DebugLevel)

	req, err := sources.CreateHTTPRequest(t.Context(), server.URL)
	require.NoError(t, err)
	req.Header.Set("Authorization", "token invented-secret")

	resp, err := sources.NewHTTPSource(logger, "test").DoRequest(req)
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.Equal(t, "token invented-secret", got)
	require.Contains(t, log.String(), "REDACTED")
	require.NotContains(t, log.String(), "invented-secret")
}
