package destinations_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/destinations"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// The default transport is replaced so that nothing can reach the network, which
// is why the test is not parallel.
func TestCloudsmithUploadGoesToTheConfiguredURL(t *testing.T) {
	original := http.DefaultTransport

	t.Cleanup(func() { http.DefaultTransport = original })

	var sent []string

	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		sent = append(sent, req.URL.String())

		return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	})

	for i, configured := range []string{
		"", "https://API.cloudsmith.io:443/v1", "http://upload.cloudsmith.io", "https://upload.example.test/base/",
		// None of these names an address to send credentials to.
		"https://", "ftp://upload.example.test", "upload.example.test", "https://upload.example.test?x=1",
	} {
		destination := destinations.NewCloudsmithDestination(destinations.CloudsmithConfig{
			URL:      configured,
			User:     "invented",
			Password: "invented",
			DestPath: "owner/repo",
		}, logrus.New())

		_, err := destination.Put(t.Context(), &core.Artifact{Name: "file"}, strings.NewReader("content"), true)
		require.Equal(t, i < 4, err == nil, configured)
	}

	require.Equal(t, []string{
		"https://upload.cloudsmith.io/owner/repo/file",
		"https://upload.cloudsmith.io/owner/repo/file",
		"https://upload.cloudsmith.io/owner/repo/file",
		"https://upload.example.test/base/owner/repo/file",
	}, sent)
}
