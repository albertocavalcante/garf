package core

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/albertocavalcante/garf/pkg/core"
)

// originTransport keeps the Authorization header off requests to any address but
// origin. It works below http.Client because the JFrog SDK replaces
// CheckRedirect and sets the credentials again when it follows a redirected POST.
type originTransport struct {
	origin *url.URL
	next   http.RoundTripper
}

// newOriginClient returns an HTTP client whose credentials stay on rawURL.
func newOriginClient(rawURL string) (*http.Client, error) {
	origin, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid JFrog URL: %w", err)
	}

	return &http.Client{
		Transport:     originTransport{origin: origin, next: http.DefaultTransport},
		CheckRedirect: core.CheckRedirect,
	}, nil
}

// RoundTrip implements http.RoundTripper.
func (t originTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !core.SameOrigin(t.origin, req.URL) {
		req = req.Clone(req.Context())
		req.Header.Del("Authorization")
		req.Header.Del("Referer")
	}

	resp, err := t.next.RoundTrip(req)
	if err != nil || req.Method != http.MethodPost || !isRedirect(resp.StatusCode) {
		return resp, err
	}

	// The SDK follows a redirected POST as a new request, so a server elsewhere
	// could send it back to the origin, credentials and all. Do not leave.
	location, err := resp.Location()
	if errors.Is(err, http.ErrNoLocation) {
		return resp, nil
	}

	if err == nil && core.SameOrigin(t.origin, location) {
		return resp, nil
	}

	resp.Body.Close()

	return nil, errors.New("refusing to follow a POST redirect to another address")
}

func isRedirect(status int) bool {
	return status >= http.StatusMultipleChoices && status < http.StatusBadRequest
}
