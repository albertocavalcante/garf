package core

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// maxRedirects is the limit of net/http's default redirect policy.
const maxRedirects = 10

const schemeHTTPS = "https"

// CheckRedirect is an http.Client.CheckRedirect policy that drops the
// Authorization header once a redirect chain leaves the scheme, host and port the
// credentials were meant for. Upgrading from HTTP to HTTPS on the default ports
// of the same host keeps them.
//
// net/http on its own also keeps the header on redirects to another port, from
// HTTPS to HTTP and to subdomains.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	origin := via[0].URL

	// Every hop counts: a server elsewhere must not choose what we then ask of
	// the origin with our credentials.
	keep := sameOrigin(origin, req.URL)
	for _, hop := range via[1:] {
		keep = keep && sameOrigin(origin, hop.URL)
	}

	if !keep {
		req.Header.Del("Authorization")
	}

	return nil
}

// sameOrigin reports whether credentials for origin may be sent to next.
func sameOrigin(origin, next *url.URL) bool {
	if !strings.EqualFold(origin.Hostname(), next.Hostname()) {
		return false
	}

	if origin.Scheme == next.Scheme {
		return effectivePort(origin) == effectivePort(next)
	}

	return origin.Scheme == "http" && next.Scheme == schemeHTTPS &&
		effectivePort(origin) == "80" && effectivePort(next) == "443"
}

func effectivePort(u *url.URL) string {
	switch {
	case u.Port() != "":
		return u.Port()
	case u.Scheme == schemeHTTPS:
		return "443"
	default:
		return "80"
	}
}
