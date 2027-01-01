package core_test

import (
	"net/url"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestIsGitHubURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		want    bool
		wantErr bool
	}{
		{
			name: "valid GitHub URL",
			url:  "https://github.com/bazelbuild/bazel/releases/download/7.2.1/bazel-7.2.1-windows-x86_64.exe",
			want: true,
		},
		{
			name: "non-GitHub URL",
			url:  "https://example.com/file.zip",
			want: false,
		},
		{
			name:    "invalid URL",
			url:     "://invalid-url",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := core.IsGitHubURL(tt.url)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestAcceptsGitHubToken(t *testing.T) {
	for location, want := range map[string]bool{
		"https://github.com/o":                       true,
		"https://api.GitHub.com:443/o":               true,
		"http://github.com/o":                        false,
		"https://github.com:8443/o":                  false,
		"https://github.com.example.test/o":          false,
		"https://[2001:db8::1%25x.github.com]/o":     false,
		"https://[2001:db8::1%25x.github.com]:443/o": false,
		"https://github.com@example.test/o":          false,
		"https://g\u0130thub.com/o":                  false,
		"https://x.g\u0130thub.com/o":                false,
		"https://\u212A.github.com/o":                false,
	} {
		u, err := url.Parse(location)
		require.NoError(t, err, location)
		require.Equal(t, want, core.AcceptsGitHubToken(u), location)
	}
}

func TestValidateGitHubURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{
			name: "valid GitHub URL",
			url:  "https://github.com/bazelbuild/bazel/releases/download/7.2.1/bazel-7.2.1-windows-x86_64.exe",
		},
		{
			name:    "non-GitHub URL",
			url:     "https://example.com/file.zip",
			wantErr: true,
		},
		{
			name:    "invalid URL",
			url:     "://invalid-url",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := core.ValidateGitHubURL(tt.url)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}
