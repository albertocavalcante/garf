package sources_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func setupTestServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write([]byte("test content"))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}
	}))
}

func createTestLogger() *logrus.Logger {
	logger := logrus.New()
	logger.SetLevel(logrus.DebugLevel)

	return logger
}

func TestGitHubSourceValidate(t *testing.T) {
	logger := createTestLogger()
	source := sources.NewGitHubSource(logger)
	require.NoError(t, source.Validate())
}

func createTestSource() *sources.GitHubSource {
	source := sources.NewGitHubSource(nil)
	source.SetClient(&http.Client{})

	return source
}

func TestGitHubSource(t *testing.T) {
	server := setupTestServer()
	defer server.Close()

	tests := []struct {
		name          string
		url           string
		validate      func(*testing.T, *sources.GitHubSource)
		validateError bool
	}{
		{
			name: "valid github release url",
			url:  server.URL + "/example/repo/releases/download/v1.0.0/artifact.zip",
			validate: func(t *testing.T, s *sources.GitHubSource) {
				require.NotNil(t, s)
			},
			validateError: false,
		},
		{
			name: "invalid url",
			url:  "not-a-url",
			validate: func(t *testing.T, s *sources.GitHubSource) {
				require.NotNil(t, s)
			},
			validateError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := createTestSource()

			// Create a test artifact to validate the URL
			artifact := &core.Artifact{
				Name:     "test-artifact",
				Version:  "1.0.0",
				Location: tt.url,
			}

			// Try to get the artifact to validate the URL
			_, err := source.Get(context.Background(), artifact)
			if tt.validateError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			tt.validate(t, source)
		})
	}
}

func TestGitHubSourceGet(t *testing.T) {
	server := setupTestServer()
	defer server.Close()

	tests := []struct {
		name          string
		artifact      *core.Artifact
		validate      func(*testing.T, *sources.GitHubSource)
		validateError bool
	}{
		{
			name: "valid artifact",
			artifact: &core.Artifact{
				Name:     "test-artifact",
				Version:  "1.0.0",
				Location: server.URL + "/example/repo/releases/download/v1.0.0/artifact.zip",
			},
			validate: func(t *testing.T, s *sources.GitHubSource) {
				require.NotNil(t, s)
			},
			validateError: false,
		},
		{
			name: "invalid artifact",
			artifact: &core.Artifact{
				Name:     "test-artifact",
				Version:  "1.0.0",
				Location: "not-a-url",
			},
			validate: func(t *testing.T, s *sources.GitHubSource) {
				require.NotNil(t, s)
			},
			validateError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := createTestSource()

			content, err := source.Get(context.Background(), tt.artifact)
			if tt.validateError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, content)
			tt.validate(t, source)
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestGitHubSourceSendsTokenOnlyToGitHub records requests instead of sending them.
func TestGitHubSourceSendsTokenOnlyToGitHub(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "invented-token")

	const withToken = "token invented-token"

	for location, want := range map[string]string{
		"https://github.com/o/r/releases/download/v1/a":     withToken,
		"https://GitHub.com/o/r/releases/download/v1/a":     withToken,
		"https://github.com:443/o/r/releases/download/v1/a": withToken,
		"https://api.github.com/repos/o/r":                  withToken,
		"http://github.com/o/r/releases/download/v1/a":      "",
		"https://github.com:8443/o/r":                       "",
		"https://127.0.0.1:8443/o/r":                        "",
		"http://localhost/o/r":                              "",
	} {
		var sent []string

		source := sources.NewGitHubSource(nil)
		source.SetClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			sent = append(sent, req.Header.Get("Authorization"))

			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("content"))}, nil
		})})

		content, err := source.Get(t.Context(), &core.Artifact{Name: "a", Location: location})
		require.NoError(t, err, location)
		require.NoError(t, content.Close())
		require.Equal(t, []string{want}, sent, location)
		require.NoError(t, source.Close())
	}
}

// TestGitHubSourceRejectsLookAlikeHosts checks that nothing is sent to hosts
// that only contain a GitHub or loopback name.
func TestGitHubSourceRejectsLookAlikeHosts(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "invented-token")

	source := sources.NewGitHubSource(nil)
	source.SetClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Errorf("request sent to %s", req.URL.Host)

		return nil, http.ErrHandlerTimeout
	})})

	for _, host := range []string{
		"[2001:db8::1%25x.github.com]",
		"[2001:db8::1%25x.github.com]:443",
		"[::1%25.github.com]",
		"g\u0130thub.com",
		"x.g\u0130thub.com",
		"\u212A.github.com",
		"localhost.example.test",
		"127.0.0.1.example.test",
		"github.com.example.test",
		"notgithub.com",
	} {
		_, err := source.Get(t.Context(), &core.Artifact{Name: "a", Location: "https://" + host + "/o/r"})
		require.ErrorContains(t, err, "not a GitHub URL", host)
	}
}

func TestGitHubSourceList(t *testing.T) {
	tests := []struct {
		name          string
		validate      func(*testing.T, *sources.GitHubSource)
		validateError bool
	}{
		{
			name: "list artifacts",
			validate: func(t *testing.T, s *sources.GitHubSource) {
				require.NotNil(t, s)
			},
			validateError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := sources.NewGitHubSource(nil)

			artifacts, err := source.List(context.Background())
			if tt.validateError {
				require.Error(t, err)
				require.Nil(t, artifacts)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, artifacts)
			tt.validate(t, source)
		})
	}
}
