package gitlab

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

// A real client against a server that pages pipelines as GitLab does (per_page defaults to 20) and filters the
// project's pipelines by ref, source and created_after. The merge request has a long history: only its two newest
// pipelines, one per ref, follow the event.
func BenchmarkRunFinderFindMergeRequest(b *testing.B) {
	const pipelines = 200
	created := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	opened := created.Add((pipelines-1)*time.Minute - 30*time.Second)
	all := make([]map[string]any, pipelines)
	for i := range all {
		id := pipelines - i
		ref := "refs/merge-requests/12/" + []string{"merge", "head"}[id%2]
		all[i] = map[string]any{"id": id, "ref": ref, "source": sourceMergeRequest, "created_at": created.Add(time.Duration(id) * time.Minute)}
	}
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		listed := all
		if !strings.Contains(r.URL.Path, "/merge_requests/") {
			listed = filterPipelines(b, all, r.URL.Query())
		}
		page, perPage := queryInt(r, "page", 1), queryInt(r, "per_page", 20)
		from, to := min((page-1)*perPage, len(listed)), min(page*perPage, len(listed))
		if to < len(listed) {
			w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
		}
		w.Header().Set("X-Page", strconv.Itoa(page))
		w.Header().Set("X-Per-Page", strconv.Itoa(perPage))
		w.Header().Set("X-Total", strconv.Itoa(len(listed)))
		w.Header().Set("X-Total-Pages", strconv.Itoa((len(listed)+perPage-1)/perPage))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(listed[from:to])
	}))
	b.Cleanup(srv.Close)
	client, err := gl.NewClient("token", gl.WithBaseURL(srv.URL+"/api/v4"), gl.WithHTTPClient(srv.Client()))
	require.NoError(b, err)
	s := runtime.NewState()
	s.Open()
	api := NewCI(client, s)
	api.state.project = testProject
	b.Run(fmt.Sprintf("pipelines=%d", pipelines), func(b *testing.B) {
		requests.Store(0)
		for b.Loop() {
			got, err := runFinder{api}.Find(b.Context(), runQuery{mergeRequest: 12, after: opened})
			require.NoError(b, err)
			require.Len(b, got, 2)
		}
		b.ReportMetric(float64(requests.Load())/float64(b.N), "requests/op")
	})
}

// GitLab's created_after is exclusive.
func filterPipelines(b *testing.B, all []map[string]any, q url.Values) []map[string]any {
	after, err := time.Parse(time.RFC3339, q.Get("created_after"))
	require.NoError(b, err)
	var out []map[string]any
	for _, p := range all {
		if p["ref"] == q.Get("ref") && p["source"] == q.Get("source") && p["created_at"].(time.Time).After(after) {
			out = append(out, p)
		}
	}
	return out
}

func queryInt(r *http.Request, key string, fallback int) int {
	if n, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return n
	}
	return fallback
}
