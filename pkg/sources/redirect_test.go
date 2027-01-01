package sources_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/stretchr/testify/require"
)

// TestSourceRedirectDoesNotCarryCredentials redirects to another port of the same host.
func TestSourceRedirectDoesNotCarryCredentials(t *testing.T) {
	var got []string

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, "content")
	}))
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	t.Cleanup(origin.Close)

	req, err := sources.CreateHTTPRequest(t.Context(), origin.URL)
	require.NoError(t, err)
	req.Header.Set("Authorization", "token invented")

	resp, err := sources.NewHTTPSource(nil, "test").DoRequest(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, []string{""}, got)
}
