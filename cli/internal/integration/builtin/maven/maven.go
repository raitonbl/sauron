// Package maven resolves a Maven coordinate to the file its repository serves.
package maven

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"io"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

const central = "https://repo.maven.apache.org/maven2"

const snapshotSuffix = "-SNAPSHOT"

// maxRead bounds what is read into memory: a checksum file or a version's maven-metadata.xml,
// a few hundred bytes each.
const maxRead = 1 << 20

var (
	errCoordinate = errors.New("maven: coordinate")
	errSidecar    = errors.New("maven: checksum file")
	// errProbed stops a download that has proved the file is there.
	errProbed = errors.New("maven: probed")
)

// sidecars are the algorithms of the checksum files a repository may publish, strongest
// first; each file's extension is the algorithm's name.
var sidecars = []service.Algorithm{service.AlgorithmSHA512, service.AlgorithmSHA256, service.AlgorithmSHA1}

// downloader wraps service.ErrNotFound for a path the repository does not have.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
}

type Resolver struct {
	base string
	get  downloader
}

// New reads the repository at repository, Maven Central when it is empty.
func New(repository string, get downloader) *Resolver {
	if repository == "" {
		repository = central
	}
	return &Resolver{base: strings.TrimSuffix(repository, "/"), get: get}
}

// Resolve proves the file is in the repository, so a registry that does not have it yet
// answers service.ErrNotFound.
func (r *Resolver) Resolve(ctx context.Context, raw string) (service.Resolved, error) {
	c, err := r.parse(raw)
	if err != nil {
		return service.Resolved{}, err
	}
	dir := r.base + "/" + strings.ReplaceAll(c.group, ".", "/") + "/" + c.artifact + "/" + c.version
	version := c.version
	if strings.HasSuffix(version, snapshotSuffix) {
		if version, err = r.newestBuild(ctx, dir, c); err != nil {
			return service.Resolved{}, err
		}
	}
	name := c.file(version)
	url := dir + "/" + name
	if err := r.get.Download(ctx, url, nil, probe{}); err != nil && !errors.Is(err, errProbed) {
		return service.Resolved{}, fmt.Errorf("maven: %q: %w", raw, err)
	}
	verify, err := r.verifier(ctx, url)
	if err != nil {
		return service.Resolved{}, err
	}
	return service.Resolved{URL: url, Name: name, Verify: verify}, nil
}

// verifier is the check of the first checksum file the repository has, nil when it has none.
func (r *Resolver) verifier(ctx context.Context, url string) (func() (hash.Hash, []byte), error) {
	for _, alg := range sidecars {
		var buf bytes.Buffer
		err := r.get.Download(ctx, url+"."+string(alg), nil, workspace.LimitWriter(&buf, maxRead))
		if errors.Is(err, service.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("maven: %w", err)
		}
		want, err := r.digest(buf.String(), alg.New().Size())
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", errSidecar, url+"."+string(alg), err)
		}
		return func() (hash.Hash, []byte) { return alg.New(), want }, nil
	}
	return nil, nil
}

// digest reads the digest of size bytes a checksum file starts with; what follows it, the
// file's name in the form of sha256sum, is ignored.
func (r *Resolver) digest(content string, size int) ([]byte, error) {
	fields := strings.Fields(content)
	if len(fields) == 0 {
		return nil, errors.New("empty")
	}
	want, err := hex.DecodeString(fields[0])
	if err != nil || len(want) != size {
		return nil, fmt.Errorf("not a digest of %d bytes in hex", size)
	}
	return want, nil
}

// snapshotMetadata is the part of a version's maven-metadata.xml that names its builds.
type snapshotMetadata struct {
	Timestamp   string            `xml:"versioning>snapshot>timestamp"`
	BuildNumber string            `xml:"versioning>snapshot>buildNumber"`
	Versions    []snapshotVersion `xml:"versioning>snapshotVersions>snapshotVersion"`
}

type snapshotVersion struct {
	Classifier string `xml:"classifier"`
	Extension  string `xml:"extension"`
	Value      string `xml:"value"`
}

// newestBuild is the newest build of the snapshot c names, in the order a repository
// offers: the version of its extension and classifier, else its timestamp and build
// number, else the snapshot itself, which is how a repository that is not unique names it.
func (r *Resolver) newestBuild(ctx context.Context, dir string, c coordinate) (string, error) {
	url := dir + "/maven-metadata.xml"
	var buf bytes.Buffer
	if err := r.get.Download(ctx, url, nil, workspace.LimitWriter(&buf, maxRead)); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return c.version, nil
		}
		return "", fmt.Errorf("maven: %w", err)
	}
	var m snapshotMetadata
	if err := xml.Unmarshal(buf.Bytes(), &m); err != nil {
		return "", fmt.Errorf("maven: %s: %w", url, err)
	}
	if i := slices.IndexFunc(m.Versions, func(v snapshotVersion) bool {
		return v.Extension == c.extension && v.Classifier == c.classifier && v.Value != ""
	}); i >= 0 {
		return m.Versions[i].Value, nil
	}
	if m.Timestamp != "" && m.BuildNumber != "" {
		return strings.TrimSuffix(c.version, snapshotSuffix) + "-" + m.Timestamp + "-" + m.BuildNumber, nil
	}
	return c.version, nil
}

// probe fails its first write: a download into it stops once the file has answered.
type probe struct{}

func (probe) Write([]byte) (int, error) { return 0, errProbed }

// coordinate is groupId:artifactId[:extension[:classifier]]:version.
type coordinate struct {
	group, artifact, extension, classifier, version string
}

const expected = "expected groupId:artifactId[:extension[:classifier]]:version"

func (r *Resolver) parse(raw string) (coordinate, error) {
	parts := strings.Split(raw, ":")
	if len(parts) < 3 || len(parts) > 5 || slices.ContainsFunc(parts, r.invalidPart) {
		return coordinate{}, fmt.Errorf("%w %q: %s", errCoordinate, raw, expected)
	}
	c := coordinate{group: parts[0], artifact: parts[1], extension: "jar", version: parts[len(parts)-1]}
	if len(parts) > 3 {
		c.extension = parts[2]
	}
	if len(parts) == 5 {
		c.classifier = parts[3]
	}
	if strings.ContainsAny(c.version, "[](),") || c.version == "LATEST" || c.version == "RELEASE" {
		return coordinate{}, fmt.Errorf("%w %q: needs an exact version, not %q", errCoordinate, raw, c.version)
	}
	return c, nil
}

// invalidPart is a part that is empty or could leave its folder of the repository.
func (r *Resolver) invalidPart(part string) bool {
	return part == "" || strings.ContainsAny(part, "/\\ \t") || strings.Contains(part, "..")
}

// file is the name of the coordinate's file at version, which is its own for a release
// and the timestamped build for a snapshot.
func (c coordinate) file(version string) string {
	name := c.artifact + "-" + version
	if c.classifier != "" {
		name += "-" + c.classifier
	}
	return name + "." + c.extension
}
