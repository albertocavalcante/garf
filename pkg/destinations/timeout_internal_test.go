package destinations

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// TestUploadTimeIsBoundedByTheContext checks that the client adds no limit of its
// own, which would cut off large uploads, and that the context still ends one.
func TestUploadTimeIsBoundedByTheContext(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	destination := NewJFrogDestination(JFrogConfig{
		URL: server.URL, User: "user", Password: "invented", DestPath: "repo",
	}, logger)
	require.Zero(t, destination.getHTTPClient().Timeout)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	artifact := &core.Artifact{Name: "tool", Location: "https://example.test/tool"}
	_, err := destination.Put(ctx, artifact, bytes.NewReader([]byte("content")), false)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// The same for Cloudsmith, whose one client serves uploads and API calls.
func TestCloudsmithClientHasNoTimeoutOfItsOwn(t *testing.T) {
	destination, ok := NewCloudsmithDestination(CloudsmithConfig{}, logrus.New()).(*CloudsmithDestination)
	require.True(t, ok)
	require.Zero(t, destination.httpClient.Timeout)
}
