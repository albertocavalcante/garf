package core_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf/core"
	pkgcore "github.com/albertocavalcante/garf/pkg/core"
	"github.com/stretchr/testify/require"
)

// recorder remembers the Authorization headers a server received.
type recorder struct {
	mu       sync.Mutex
	headers  []string
	referers []string
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.headers = append(r.headers, req.Header.Get("Authorization"))
	r.referers = append(r.referers, req.Referer())

	_, _ = w.Write([]byte(`{"version":"7.0.0"}`))
}

func (r *recorder) received() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.headers
}

// redirectingClient returns a client for a server that redirects every request
// to another one, and the record of what that other server received.
func redirectingClient(t *testing.T, status int) (*core.JFrogClient, *recorder) {
	t.Helper()

	elsewhere := &recorder{}
	target := httptest.NewServer(elsewhere)
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, target.URL+req.URL.Path, status)
	}))
	t.Cleanup(origin.Close)

	client, err := core.NewJFrogClient(&core.JFrogConfig{Url: origin.URL + "/", User: "invented", Password: "invented"})
	require.NoError(t, err)

	return client, elsewhere
}

func TestJFrogClientRedirectedGetCarriesNoCredentials(t *testing.T) {
	client, elsewhere := redirectingClient(t, http.StatusFound)

	_, err := client.GetVersion()
	require.NoError(t, err)
	require.Equal(t, []string{""}, elsewhere.received())
}

func TestJFrogClientRedirectedPutCarriesNoCredentials(t *testing.T) {
	// A 307 would not be followed, as the SDK's file body cannot be sent twice.
	client, elsewhere := redirectingClient(t, http.StatusFound)

	// The outcome of the upload does not matter here, only what was sent.
	_ = client.UploadGenericArtifact(&pkgcore.Artifact{Location: "repo/file"}, strings.NewReader("content"), nil)

	require.NotEmpty(t, elsewhere.received())

	for _, header := range elsewhere.received() {
		require.Empty(t, header)
	}
}

func TestJFrogClientRefusesPostRedirect(t *testing.T) {
	client, elsewhere := redirectingClient(t, http.StatusTemporaryRedirect)

	_, err := client.Aql(`items.find({})`)
	require.Error(t, err)
	require.Empty(t, elsewhere.received())
}

// The redirect policy covers the usual paths, and the SDK replaces it for some
// requests, so the transport is checked on its own.
func TestJFrogClientTransportCarriesNoCredentialsElsewhere(t *testing.T) {
	client, _ := redirectingClient(t, http.StatusFound)

	other := &recorder{}
	server := httptest.NewServer(other)
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "invented")
	req.Header.Set("Referer", "http://example.test/?token=invented")

	resp, err := client.Client().GetHttpClient().GetClient().Transport.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, []string{""}, other.received())
	require.Equal(t, []string{""}, other.referers)
}

func TestJFrogClientPutDoesNotPassTheURLInReferer(t *testing.T) {
	elsewhere := &recorder{}
	target := httptest.NewServer(elsewhere)
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	t.Cleanup(origin.Close)

	client, err := core.NewJFrogClient(&core.JFrogConfig{Url: origin.URL + "/", User: "invented", Password: "invented"})
	require.NoError(t, err)
	require.NoError(t, client.Put(t.Context(), origin.URL+"/file?token=invented", strings.NewReader("content")))
	require.Equal(t, []string{""}, elsewhere.referers)
}
