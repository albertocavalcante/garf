package core

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// maxRedirects is the limit of net/http's default redirect policy.
const maxRedirects = 10

const schemeHTTPS = "https"

// CheckRedirect is an http.Client.CheckRedirect policy that fails a redirect
// which changes the method, and drops the Authorization and Referer headers once
// a redirect chain leaves the scheme, host and port the request was meant for.
//
// net/http on its own keeps the header on redirects to another port, from HTTPS
// to HTTP and to subdomains.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	// net/http turns a PUT answered with 301, 302 or 303 into a GET without the
	// body, whose success would then pass for the upload's.
	if method := via[0].Method; req.Method != method {
		return fmt.Errorf("refusing a redirect that turns %s into %s", method, req.Method)
	}

	origin := via[0].URL

	// Every hop counts: a server elsewhere must not choose what we then ask of
	// the origin with our credentials.
	keep := SameOrigin(origin, req.URL)
	for _, hop := range via[1:] {
		keep = keep && SameOrigin(origin, hop.URL)
	}

	if !keep {
		req.Header.Del("Authorization")
		// net/http puts the previous URL here, query string and any token in it.
		req.Header.Del("Referer")
	}

	return nil
}

// SameOrigin reports whether next has the scheme, host and port of origin, so
// that credentials for origin may be sent to it.
func SameOrigin(origin, next *url.URL) bool {
	return origin.Scheme == next.Scheme &&
		sameHost(origin.Hostname(), next.Hostname()) &&
		effectivePort(origin) == effectivePort(next)
}

// sameHost compares host names, ignoring case only between ASCII names: Unicode
// case folding would match different domains.
func sameHost(a, b string) bool {
	return a == b || isASCII(a) && isASCII(b) && strings.EqualFold(a, b)
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}

	return true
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
