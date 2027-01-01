package core_test

import (
	"net/http"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestCheckRedirect(t *testing.T) {
	const origin = "https://registry.example.test/a"

	for name, tc := range map[string]struct {
		chain []string // origin first, then every hop
		keep  bool
	}{
		"same origin":         {[]string{origin, "https://registry.example.test/b"}, true},
		"explicit port":       {[]string{origin, "https://REGISTRY.example.test:443/b"}, true},
		"upgrade to HTTPS":    {[]string{"http://registry.example.test/a", origin}, false},
		"downgrade to HTTP":   {[]string{origin, "http://registry.example.test/b"}, false},
		"downgrade, port 443": {[]string{origin, "http://registry.example.test:443/b"}, false},
		"upgrade other port":  {[]string{"http://registry.example.test:8080/a", origin}, false},
		"other port":          {[]string{origin, "https://registry.example.test:8443/b"}, false},
		"subdomain":           {[]string{origin, "https://cdn.registry.example.test/b"}, false},
		"look-alike":          {[]string{origin, "https://registry.example.test.invalid/b"}, false},
		"Unicode fold":        {[]string{"https://k.example.test/a", "https://\u212a.example.test/b"}, false},
		"via another host":    {[]string{origin, "https://other.example.test/b", origin}, false},
	} {
		t.Run(name, func(t *testing.T) {
			requests := make([]*http.Request, len(tc.chain))

			for i, location := range tc.chain {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, location, nil)
				require.NoError(t, err)

				requests[i] = req
			}

			next := requests[len(requests)-1]
			next.Header.Set("Authorization", "invented")

			require.NoError(t, core.CheckRedirect(next, requests[:len(requests)-1]))
			require.Equal(t, tc.keep, next.Header.Get("Authorization") != "")
		})
	}
}

func TestCheckRedirectStopsLoops(t *testing.T) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test", nil)
	require.NoError(t, err)

	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = req
	}

	require.ErrorContains(t, core.CheckRedirect(req, via), "10 redirects")
}
