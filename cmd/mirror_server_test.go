package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf/cmd"
	"github.com/albertocavalcante/garf/pkg/testutil"
	"github.com/stretchr/testify/require"
)

// upload is one PUT received by a fakeRegistry.
type upload struct {
	path     string
	user     string
	password string
	body     string
}

// fakeRegistry serves downloads with the content "content" and records uploads.
type fakeRegistry struct {
	*httptest.Server

	mu      sync.Mutex
	gets    []string
	uploads []upload
}

// newFakeRegistry also clears credentials that the machine running the test may have.
func newFakeRegistry(t *testing.T) *fakeRegistry {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NETRC", filepath.Join(home, "netrc"))

	for _, key := range []string{
		"GITHUB_TOKEN",
		"JFROG_URL", "JFROG_USER", "JFROG_PASSWORD",
		"REGISTRY_URL", "REGISTRY_USER", "REGISTRY_PASSWORD", "REGISTRY_TYPE",
	} {
		t.Setenv(key, "")
	}

	f := &fakeRegistry{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		f.mu.Lock()
		defer f.mu.Unlock()

		if r.Method != http.MethodPut {
			f.gets = append(f.gets, r.URL.Path)
			_, _ = io.WriteString(w, "content")

			return
		}

		user, password, _ := r.BasicAuth()
		f.uploads = append(f.uploads, upload{path: r.URL.Path, user: user, password: password, body: string(body)})

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeRegistry) received() []upload {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.uploads)
}

// runMirrorCmd runs the mirror command the way the binary does, flag defaults included.
func runMirrorCmd(args ...string) error {
	command := cmd.NewMirrorCmd()
	command.SetArgs(args)
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)

	return command.Execute()
}

// TestMirrorCmdJFrogCredentials covers the documented JFROG_* variables and --jfrog-* flags.
func TestMirrorCmdJFrogCredentials(t *testing.T) {
	const asset = "/o/r/releases/download/v1/tool.bin"

	for name, tc := range map[string]struct {
		env  bool
		args []string
	}{
		"environment":            {env: true},
		"flags":                  {},
		"explicit registry type": {env: true, args: []string{"--registry-type", "JFrog"}},
	} {
		t.Run(name, func(t *testing.T) {
			registry := newFakeRegistry(t)
			args := append([]string{"-s", registry.URL + asset, "-d", "tools-local"}, tc.args...)

			if tc.env {
				t.Setenv("JFROG_URL", registry.URL)
				t.Setenv("JFROG_USER", "jfrog-user")
				t.Setenv("JFROG_PASSWORD", "jfrog-pass")
			} else {
				args = append(args, "--jfrog-url", registry.URL, "--jfrog-user", "jfrog-user", "--jfrog-password", "jfrog-pass")
			}

			require.NoError(t, runMirrorCmd(args...))
			require.Equal(t, []upload{{
				path:     "/artifactory/tools-local/github.com/o/r/v1/tool.bin",
				user:     "jfrog-user",
				password: "jfrog-pass",
				body:     "content",
			}}, registry.received())
		})
	}
}

func TestMirrorCmdKeepsEnvironmentPasswordOnItsAddress(t *testing.T) {
	configured := newFakeRegistry(t)
	other := newFakeRegistry(t)

	t.Setenv("JFROG_URL", configured.URL)
	t.Setenv("JFROG_USER", "jfrog-user")
	t.Setenv("JFROG_PASSWORD", "jfrog-pass")

	err := runMirrorCmd("-s", configured.URL+"/o/r/releases/download/v1/tool.bin", "-d", "tools-local",
		"--jfrog-url", other.URL)
	require.Error(t, err)
	require.Empty(t, other.received())
	require.Empty(t, configured.received())
}

// A default netrc entry must not revive a URL that was rejected. The dry run
// keeps the test off the network should that happen.
func TestMirrorCmdRejectsMistypedSchemeDespiteNetrc(t *testing.T) {
	registry := newFakeRegistry(t)
	t.Setenv("NETRC", testutil.CreateTemporaryNetrc(t, "default login netrc-user password invented\n"))

	err := runMirrorCmd("-s", registry.URL+"/o/r/releases/download/v1/tool.bin", "-d", "tools-local",
		"--jfrog-url", "https:/registry.example.test", "--dry-run")
	require.ErrorContains(t, err, "mistyped scheme")
}
