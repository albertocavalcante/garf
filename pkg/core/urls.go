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

	host := strings.ToLower(parsedURL.Hostname())
	if host == "127.0.0.1" || host == "localhost" {
		return true, nil
	}

	return isGitHubHost(host), nil
}

// AcceptsGitHubToken reports whether a GitHub token may be sent to u: only over
// HTTPS, on the default port, to github.com or one of its subdomains.
func AcceptsGitHubToken(u *url.URL) bool {
	return u.Scheme == "https" &&
		(u.Port() == "" || u.Port() == "443") &&
		isGitHubHost(strings.ToLower(u.Hostname()))
}

// isGitHubHost reports whether the lowercase host name is github.com or one of
// its subdomains. Only DNS name characters pass: the zone of an IPv6 address, as
// in [2001:db8::1%25x.github.com], could otherwise end in ".github.com".
func isGitHubHost(host string) bool {
	if strings.Trim(host, "abcdefghijklmnopqrstuvwxyz0123456789-.") != "" {
		return false
	}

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
