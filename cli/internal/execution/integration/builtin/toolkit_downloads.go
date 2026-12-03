package builtin

import (
	"context"
	"io"
	"net/textproto"
	"net/url"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func (t *toolkit) FileIsDownloaded(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, t.ws.Fetch, rawURL, alias, headers)
	return ctx, err
}

func (t *toolkit) FileIsDownloadedAgain(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, t.ws.FetchAgain, rawURL, alias, headers)
	return ctx, err
}

type workspaceFetch func(ctx context.Context, src workspace.Source, alias string, fetch workspace.FetchFunc) (string, error)

func (t *toolkit) download(ctx context.Context, get workspaceFetch, rawURL, alias string, headers []service.Header) (string, error) {
	var name string
	if u, err := url.Parse(rawURL); err == nil {
		name = u.Path
	}
	return get(ctx, workspace.Source{Key: t.downloadKey(rawURL, headers), Name: name}, alias, func(ctx context.Context, w io.Writer) error {
		return t.downloader.Download(ctx, rawURL, headers, w)
	})
}

// Headers are sorted, so their order in the table does not make another download.
func (t *toolkit) downloadKey(rawURL string, headers []service.Header) string {
	lines := make([]string, 0, len(headers))
	for _, h := range headers {
		lines = append(lines, textproto.CanonicalMIMEHeaderKey(h.Name)+": "+h.Value)
	}
	slices.Sort(lines)
	return strings.Join(append([]string{rawURL}, lines...), "\n")
}

// Downloads r when it is a URL.
func (t *toolkit) resolveFileRef(ctx context.Context, r service.FileRef) (string, error) {
	if r.URL != "" {
		return t.download(ctx, t.ws.Fetch, r.URL, "", nil)
	}
	return t.files.GetFile(r.Alias)
}

func (t *toolkit) onFile(alias string, check func(path string) error) error {
	p, err := t.files.GetFile(alias)
	if err != nil {
		return err
	}
	return check(p)
}
