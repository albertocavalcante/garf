package mirror_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/destinations"
	"github.com/albertocavalcante/garf/pkg/mirror"
	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// TestDryRunModes counts the requests each dry run mode sends.
func TestDryRunModes(t *testing.T) {
	var archive bytes.Buffer

	writer := zip.NewWriter(&archive)
	entry, err := writer.Create("tool")
	require.NoError(t, err)
	_, err = io.WriteString(entry, "content")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	checksum := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))

	var downloads, uploads atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			uploads.Add(1)
			w.WriteHeader(http.StatusCreated)

			return
		}

		downloads.Add(1)

		_, _ = w.Write(archive.Bytes())
	}))
	t.Cleanup(server.Close)

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	m := mirror.NewDefaultMirror(logger)
	require.NoError(t, m.AddSource("generic", sources.NewGenericSource(logger)))
	require.NoError(t, m.AddDestination("repo", destinations.NewJFrogDestination(destinations.JFrogConfig{
		URL: server.URL, User: "user", Password: "invented", DestPath: "repo",
	}, logger)))

	run := func(mode, checksum string) mirror.MirrorResult {
		results := m.Mirror(t.Context(), []*core.Artifact{{Name: "tool.zip", Location: server.URL + "/tool.zip"}},
			&core.MirrorOptions{DryRun: true, DryRunMode: mode, Unzip: true, Checksum: checksum})

		return <-results
	}

	require.NoError(t, run("all", "0000").Error)
	require.Zero(t, downloads.Load())

	result := run("upload", checksum)
	require.NoError(t, result.Error)
	require.Equal(t, "tool", result.Artifact.Name)
	require.Contains(t, result.DestinationPath, "/tool")
	require.Equal(t, int32(1), downloads.Load())

	require.ErrorContains(t, run("upload", "0000").Error, "checksum mismatch")

	require.Zero(t, uploads.Load())
}
