package gitlab

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

// A real client against a real server, so the cost of reading the artifact's body is measured.
func BenchmarkArtifactExists(b *testing.B) {
	for _, size := range []int64{1 << 20, 128 << 20} {
		b.Run(fmt.Sprintf("size=%dMiB", size>>20), func(b *testing.B) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
				_, _ = io.CopyN(w, zeros{}, size)
			}))
			b.Cleanup(srv.Close)
			client, err := gl.NewClient("token", gl.WithBaseURL(srv.URL+"/api/v4"), gl.WithHTTPClient(srv.Client()))
			require.NoError(b, err)
			api := NewCI(client, runtime.NewState())
			api.state.project = testProject
			for b.Loop() {
				exists, err := api.artifactExists(b.Context(), expect.Job{ID: 1, Name: "build"}, "dist/app.tgz")
				require.NoError(b, err)
				require.True(b, exists)
			}
		})
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
