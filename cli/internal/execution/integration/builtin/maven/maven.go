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

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

const mavenCentralURL = "https://repo.maven.apache.org/maven2"

const snapshotSuffix = "-SNAPSHOT"

// Bounds what is read into memory: a checksum file or a version's maven-metadata.xml, a few hundred
// bytes each.
const maxRead = 1 << 20

var (
	errCoordinate   = errors.New("maven: coordinate")
	errChecksumFile = errors.New("maven: checksum file")
	// Stops a download that has proved the file is there.
	errProbed = errors.New("maven: probed")
)

// Strongest first; each file's extension is the algorithm's name.
var checksumFileAlgorithms = []service.Algorithm{service.AlgorithmSHA512, service.AlgorithmSHA256, service.AlgorithmSHA1}

// Wraps service.ErrNotFound for a path the repository does not have.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
}

type Resolver struct {
	repositoryURL string
	downloader    downloader
}

// Maven Central when repository is empty.
func New(repository string, get downloader) *Resolver {
	if repository == "" {
		repository = mavenCentralURL
	}
	return &Resolver{repositoryURL: strings.TrimSuffix(repository, "/"), downloader: get}
}

// Proves the file is in the repository, so a registry that does not have it yet answers
// service.ErrNotFound.
func (r *Resolver) Resolve(ctx context.Context, raw string) (service.ResolvedPackage, error) {
	c, err := r.parseCoordinate(raw)
	if err != nil {
		return service.ResolvedPackage{}, err
	}
	dir := r.repositoryURL + "/" + strings.ReplaceAll(c.group, ".", "/") + "/" + c.artifact + "/" + c.version
	version := c.version
	if strings.HasSuffix(version, snapshotSuffix) {
		if version, err = r.newestBuild(ctx, dir, c); err != nil {
			return service.ResolvedPackage{}, err
		}
	}
	name := c.fileName(version)
	url := dir + "/" + name
	if err := r.downloader.Download(ctx, url, nil, existenceProbe{}); err != nil && !errors.Is(err, errProbed) {
		return service.ResolvedPackage{}, fmt.Errorf("maven: %q: %w", raw, err)
	}
	verify, err := r.checksumVerifier(ctx, url)
	if err != nil {
		return service.ResolvedPackage{}, err
	}
	return service.ResolvedPackage{URL: url, Name: name, Verify: verify}, nil
}

// nil when the repository publishes no checksum file.
func (r *Resolver) checksumVerifier(ctx context.Context, url string) (func() (hash.Hash, []byte), error) {
	for _, alg := range checksumFileAlgorithms {
		var buf bytes.Buffer
		err := r.downloader.Download(ctx, url+"."+string(alg), nil, workspace.LimitWriter(&buf, maxRead))
		if errors.Is(err, service.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("maven: %w", err)
		}
		want, err := r.parseChecksumFile(buf.String(), alg.New().Size())
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", errChecksumFile, url+"."+string(alg), err)
		}
		return func() (hash.Hash, []byte) { return alg.New(), want }, nil
	}
	return nil, nil
}

// The digest comes first; the file's name after it, in the form of sha256sum, is ignored.
func (r *Resolver) parseChecksumFile(content string, size int) ([]byte, error) {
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

// In the order a repository offers: the version of its extension and classifier, else its timestamp
// and build number, else the snapshot itself, as a non-unique repository names it.
func (r *Resolver) newestBuild(ctx context.Context, dir string, c coordinate) (string, error) {
	url := dir + "/maven-metadata.xml"
	var buf bytes.Buffer
	if err := r.downloader.Download(ctx, url, nil, workspace.LimitWriter(&buf, maxRead)); err != nil {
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

// Fails its first write: a download into it stops once the file has answered.
type existenceProbe struct{}

func (existenceProbe) Write([]byte) (int, error) { return 0, errProbed }

type coordinate struct {
	group, artifact, extension, classifier, version string
}

const coordinateFormat = "expected groupId:artifactId[:extension[:classifier]]:version"

func (r *Resolver) parseCoordinate(raw string) (coordinate, error) {
	parts := strings.Split(raw, ":")
	if len(parts) < 3 || len(parts) > 5 || slices.ContainsFunc(parts, r.invalidPart) {
		return coordinate{}, fmt.Errorf("%w %q: %s", errCoordinate, raw, coordinateFormat)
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

// Reports a part that is empty or could leave its folder of the repository.
func (r *Resolver) invalidPart(part string) bool {
	return part == "" || strings.ContainsAny(part, "/\\ \t") || strings.Contains(part, "..")
}

// version is the coordinate's own for a release and the timestamped build for a snapshot.
func (c coordinate) fileName(version string) string {
	name := c.artifact + "-" + version
	if c.classifier != "" {
		name += "-" + c.classifier
	}
	return name + "." + c.extension
}
