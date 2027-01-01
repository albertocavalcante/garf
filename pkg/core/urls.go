package core

import (
	"fmt"
	"net/url"
	"strings"
)

const (
	// GitHubHost is the standard GitHub hostname.
	GitHubHost = "github.com"
)

// IsGitHubURL checks if a URL is from GitHub.
// The loopback hosts 127.0.0.1 and localhost also count, so that tests can stand
// in a local server for GitHub. That does not make them receive GitHub
// credentials: see AcceptsGitHubToken.
func IsGitHubURL(urlStr string) (bool, error) {
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return false, fmt.Errorf("failed to parse URL: %w", err)
	}

	host := dnsHostname(parsedURL)
	if host == "127.0.0.1" || host == "localhost" {
		return true, nil
	}

	return isGitHubHost(host), nil
}

// AcceptsGitHubToken reports whether a GitHub token may be sent to u: only over
// HTTPS, on the default port, to github.com or one of its subdomains.
func AcceptsGitHubToken(u *url.URL) bool {
	return u.Scheme == schemeHTTPS &&
		(u.Port() == "" || u.Port() == "443") &&
		isGitHubHost(dnsHostname(u))
}

// dnsHostname returns the host name of u in lowercase, or "" if it holds anything
// but ASCII letters, digits, "-" and ".". The check comes before lowercasing:
// strings.ToLower turns U+0130 into a plain "i", while a request would go to the
// domain that the original spelling names. It also excludes the zone of an IPv6
// address, as in [2001:db8::1%25x.github.com].
func dnsHostname(u *url.URL) string {
	host := u.Hostname()
	for _, c := range []byte(host) {
		letter := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		if !letter && (c < '0' || c > '9') && c != '-' && c != '.' {
			return ""
		}
	}

	return strings.ToLower(host)
}

func isGitHubHost(host string) bool {
	return host == GitHubHost || strings.HasSuffix(host, "."+GitHubHost)
}

// ValidateGitHubURL validates that the given URL is a GitHub URL.
// Returns an error if the URL is invalid or not from GitHub, as IsGitHubURL defines it.
func ValidateGitHubURL(urlStr string) error {
	isGitHub, err := IsGitHubURL(urlStr)
	if err != nil {
		return err
	}

	if !isGitHub {
		return fmt.Errorf("not a GitHub URL: %s", urlStr)
	}

	return nil
}
