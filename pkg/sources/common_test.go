package sources_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/albertocavalcante/garf/pkg/sources"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// TestConcurrentGetSharesOneTempDir shares a source between downloads, as garf.Client does.
// Run it with -race to check the access to the temporary directory.
func TestConcurrentGetSharesOneTempDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp) // Windows

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "content")
	}))
	t.Cleanup(server.Close)

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	source := sources.NewGenericSource(logger)

	const downloads = 16

	var wg sync.WaitGroup

	errs := make([]error, downloads)
	start := make(chan struct{})

	for i := range downloads {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			content, err := source.Get(t.Context(), &core.Artifact{Name: "tool.bin", Location: server.URL})
			if err == nil {
				err = content.Close()
			}

			errs[i] = err
		}()
	}

	close(start)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	require.NoError(t, source.Close())
	require.NoDirExists(t, tmp+string(os.PathSeparator)+entries[0].Name())
}
