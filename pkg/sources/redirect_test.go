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

func TestSourceRedirectDoesNotPassTheURLInReferer(t *testing.T) {
	var referers []string

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The first hop is the one that would name the URL with the token.
		referers = append(referers, r.Referer())

		if r.URL.Path == "/final" {
			return
		}

		http.Redirect(w, r, "/final", http.StatusFound)
	}))
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/hop", http.StatusFound)
	}))
	t.Cleanup(origin.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, origin.URL+"/file?token=invented", nil)
	require.NoError(t, err)

	resp, err := sources.NewHTTPSource(nil, "test").DoRequest(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, []string{"", ""}, referers)
}
