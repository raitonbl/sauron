package integration

import (
	"strings"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var algorithmPlaceholder = "{enum:" + strings.Join(enumOf(service.Algorithms), ",") + "}"

var (
	sentenceFileIsDownloaded = sentence{
		text:        `the file "{url}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the URL as a scenario file named by the alias, which later steps, {{ .Files.<alias> }} and plugins use. A URL the scenario has already downloaded is reused; the matching server of http.servers gives the credentials, and transport errors, 5xx and 429 are retried up to http.download.max_attempts.",
		example:     `the file "https://downloads.example.com/app/1.4.0/app-linux-amd64.zip" is downloaded as "app"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter2(s.Tools.FileIsDownloaded))
		},
	}
	sentenceFileIsDownloadedWithHeaders = sentence{
		text:        `the file "{url}" is downloaded as "{string}" with the headers {table}`,
		keyword:     keywordWhen,
		table:       service.HeadersTable,
		description: "Downloads the URL as the sentence without headers does, sending each row of the table as a request header; the same URL with other headers is another download. The header column is required, and credentials are refused: Authorization, Proxy-Authorization, Cookie and any header the server's security sets.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" is downloaded as "app" with the headers:
  | header | value           |
  | Accept | application/zip |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileIsDownloaded) },
	}
	sentenceFileIsDownloadedAgain = sentence{
		text:        `the file "{url}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the URL again, into a new file the alias then names, even when the scenario has downloaded it before: for a file that changes during the scenario.",
		example:     `the file "https://downloads.example.com/app/latest/app.zip" is downloaded again as "latest"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter2(s.Tools.FileIsDownloadedAgain))
		},
	}
	sentenceFileIsDownloadedAgainWithHeaders = sentence{
		text:        `the file "{url}" is downloaded again as "{string}" with the headers {table}`,
		keyword:     keywordWhen,
		table:       service.HeadersTable,
		description: "Downloads the URL again, as the sentence without headers does, sending each row of the table as a request header. The header column is required, and credentials are refused.",
		example: `the file "https://downloads.example.com/app/latest/app.zip" is downloaded again as "latest" with the headers:
  | header | value           |
  | Accept | application/zip |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileIsDownloadedAgain) },
	}
)

var (
	sentenceFileShouldHaveChecksum = sentence{
		text:        `file "{string}" should have the ` + algorithmPlaceholder + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Checks the scenario file named by the alias has the digest, computed with the algorithm; the digest is hex, in any case.",
		example:     `file "app" should have the sha256 checksum "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldHaveChecksum) },
	}
	sentenceFileShouldMatchChecksumFile = sentence{
		text:        `file "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Checks the scenario file against a checksum file, named by its alias or by a URL downloaded on first use: a bare digest, sha256sum lines or the BSD form, matched on the file's original name. The digest's length gives the algorithm.",
		example:     `file "app" should match the checksum file "https://downloads.example.com/app/1.4.0/SHA256SUMS"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldMatchChecksumFile) },
	}
	sentenceChecksumIsSaved = sentence{
		text:        `the ` + algorithmPlaceholder + ` checksum of file "{string}" is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the lowercase hex digest of the scenario file, computed with the algorithm, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `the sha256 checksum of file "app" is saved as "appDigest"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ChecksumIsSaved) },
	}
)

var (
	sentenceArchiveShouldContainEntry = sentence{
		text:        `archive "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the archive, a scenario file named by its alias, has a file entry with exactly the path. The format is detected from the file's bytes: zip (and so jar, war, ear, apk and the rest of the zip family, even behind a prefix), and tar, plain or compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli (brotli has no magic number: when its first bytes do not show it, as incompressible content's do not, only a file named *.br is taken for it); a compressed file that holds no tar is one entry. Directory entries are ignored, and an archive with an entry that leaves it (.., an absolute path) or that is a symbolic link, a hard link, a device or a named pipe is refused.",
		example:     `archive "app" should contain "bin/app"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContainEntry) },
	}
	sentenceArchiveShouldNotContainEntry = sentence{
		text:        `archive "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the archive, a scenario file named by its alias, has no file entry with the path.",
		example:     `archive "app" should not contain ".env"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldNotContainEntry) },
	}
	sentenceArchiveShouldContain = sentence{
		text:        `archive "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks each row of the table matches at least one file entry of the archive: one whose path the entry glob matches and, when the cells are filled, with that size and sha256. Only entry is required; directory entries are ignored, and archive.max_entries and archive.max_extracted_size bound what is read.",
		example: `archive "app" should contain:
  | entry          | size  |
  | bin/app        | 12MiB |
  | config/*.yaml  |       |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContain) },
	}
	sentenceArchiveShouldContainExactly = sentence{
		text:        `archive "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the archive as the entries table does, and fails when a file entry matches no row.",
		example: `archive "app" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContainExactly) },
	}
	sentenceArchiveShouldNotContain = sentence{
		text:        `archive "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the archive matches a row of the table.",
		example: `archive "app" should not contain:
  | entry   |
  | **/.env |
  | *.pem   |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldNotContain) },
	}
	sentenceArchiveEntryShouldContain = sentence{
		text:        `archive "{string}" entry "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry, read up to archive.max_extracted_size, contains the text.",
		example:     `archive "app" entry "VERSION" should contain "1.4.0"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldContain) },
	}
	sentenceArchiveEntryShouldNotContain = sentence{
		text:        `archive "{string}" entry "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry does not contain the text.",
		example:     `archive "app" entry "config/app.yaml" should not contain "SNAPSHOT"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldNotContain) },
	}
	sentenceArchiveEntryShouldMatch = sentence{
		text:        `archive "{string}" entry "{string}" should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry matches the regular expression (Go RE2 syntax).",
		example:     `archive "app" entry "VERSION" should match "^\d+\.\d+\.\d+$"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldMatch) },
	}
	sentenceArchiveEntryShouldNotMatch = sentence{
		text:        `archive "{string}" entry "{string}" should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry does not match the regular expression (Go RE2 syntax).",
		example:     `archive "app" entry "config/app.yaml" should not match "password: .+"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldNotMatch) },
	}
	sentenceArchiveEntryIsSaved = sentence{
		text:        `archive "{string}" entry "{string}" is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the content of the archive's entry, which must be UTF-8 text no larger than archive.max_extracted_size, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `archive "app" entry "VERSION" is saved as "appVersion"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryIsSaved) },
	}
	sentenceArchiveEntryIsExtracted = sentence{
		text:        `archive "{string}" entry "{string}" is extracted as "{string}"`,
		keyword:     keywordWhen,
		description: "Extracts the archive's entry as a scenario file named by the alias, which later steps, {{ .Files.<alias> }} and plugins use.",
		example:     `archive "app" entry "bin/app" is extracted as "binary"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryIsExtracted) },
	}
	sentenceDownloadedArchiveShouldContain = sentence{
		text:        `the file "{url}" downloaded as "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the URL as the alias, as the download sentence does and reusing an earlier download, then checks the archive as the entries table does.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" downloaded as "app" should contain:
  | entry   | size  |
  | bin/app | 12MiB |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.DownloadedArchiveShouldContain) },
	}
	sentenceDownloadedArchiveShouldContainExactly = sentence{
		text:        `the file "{url}" downloaded as "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the URL as the alias, as the download sentence does, then checks the archive as the exact entries table does.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" downloaded as "app" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.DownloadedArchiveShouldContainExactly)
		},
	}
)

var (
	sentenceWorkflowArtifactIsDownloaded = sentence{
		text:        `the workflow artifact "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the workflow has finished, then downloads its artifact with the name, the newest that has not expired, as a scenario file named by the alias; it is reused afterwards. GitHub only: GitLab keeps artifacts on jobs, and Argo cannot serve them.",
		example:     `the workflow artifact "dist" is downloaded as "dist"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactIsDownloaded) },
	}
	sentenceWorkflowArtifactIsDownloadedAgain = sentence{
		text:        `the workflow artifact "{string}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the workflow's artifact again, into a new file the alias then names, even when the scenario has downloaded it before. GitHub only.",
		example:     `the workflow artifact "dist" is downloaded again as "dist_again"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.WorkflowArtifactIsDownloadedAgain)
		},
	}
	sentenceWorkflowArtifactShouldContain = sentence{
		text:        `the workflow artifact "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the workflow's artifact on first use, then checks it, a zip archive, as the entries table of an archive does. GitHub only.",
		example: `the workflow artifact "dist" should contain:
  | entry         |
  | app-linux.zip |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldContain) },
	}
	sentenceWorkflowArtifactShouldContainExactly = sentence{
		text:        `the workflow artifact "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the workflow's artifact as its entries table does, and fails when a file entry matches no row. GitHub only.",
		example: `the workflow artifact "dist" should contain exactly:
  | entry           |
  | app-linux.zip   |
  | app-darwin.zip  |`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.WorkflowArtifactShouldContainExactly)
		},
	}
	sentenceWorkflowArtifactShouldNotContain = sentence{
		text:        `the workflow artifact "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the workflow's artifact matches a row of the table. GitHub only.",
		example: `the workflow artifact "dist" should not contain:
  | entry  |
  | *.tmp  |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldNotContain) },
	}
	sentenceWorkflowArtifactShouldHaveChecksum = sentence{
		text:        `the workflow artifact "{string}" should have the ` + algorithmPlaceholder + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the workflow's artifact on first use, then checks it has the digest, computed with the algorithm; the digest is hex, in any case. GitHub only.",
		example:     `the workflow artifact "dist" should have the sha256 checksum "{{ .Values.distDigest }}"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.WorkflowArtifactShouldHaveChecksum)
		},
	}
	sentenceWorkflowArtifactShouldMatchChecksumFile = sentence{
		text:        `the workflow artifact "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the workflow's artifact on first use, then checks it against a checksum file, named by its alias or by a URL, as a scenario file's checksum file check does. GitHub only.",
		example:     `the workflow artifact "dist" should match the checksum file "sums"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.WorkflowArtifactShouldMatchChecksumFile)
		},
	}
)

var (
	sentenceJobArtifactIsDownloaded = sentence{
		text:        `job "{string}" artifact "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the job has finished, then downloads the file at the path in its artifacts as a scenario file named by the alias; it is reused afterwards. The name must select one job, not several matrix members. GitLab only: GitHub ties artifacts to the workflow, and Argo cannot serve them.",
		example:     `job "build" artifact "dist/app.zip" is downloaded as "app"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactIsDownloaded) },
	}
	sentenceJobArtifactIsDownloadedAgain = sentence{
		text:        `job "{string}" artifact "{string}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the file of the job's artifacts again, into a new file the alias then names, even when the scenario has downloaded it before. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" is downloaded again as "app_again"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactIsDownloadedAgain) },
	}
	sentenceJobArtifactsAreDownloaded = sentence{
		text:        `job "{string}" artifacts are downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the job has finished, then downloads its whole artifacts archive, a zip, as a scenario file named by the alias; it is reused afterwards. The name must select one job, not several matrix members. GitLab only.",
		example:     `job "build" artifacts are downloaded as "build"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsAreDownloaded) },
	}
	sentenceJobArtifactsAreDownloadedAgain = sentence{
		text:        `job "{string}" artifacts are downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the job's artifacts archive again, into a new file the alias then names, even when the scenario has downloaded it before. GitLab only.",
		example:     `job "build" artifacts are downloaded again as "build_again"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsAreDownloadedAgain) },
	}
	sentenceJobArtifactShouldContain = sentence{
		text:        `job "{string}" artifact "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it, an archive, as the entries table of an archive does; every member of a matrix job is checked. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should contain:
  | entry   |
  | bin/app |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldContain) },
	}
	sentenceJobArtifactShouldContainExactly = sentence{
		text:        `job "{string}" artifact "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the file of the job's artifacts as its entries table does, and fails when a file entry matches no row. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldContainExactly) },
	}
	sentenceJobArtifactShouldNotContain = sentence{
		text:        `job "{string}" artifact "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the file of the job's artifacts matches a row of the table. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should not contain:
  | entry |
  | *.pem |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldNotContain) },
	}
	sentenceJobArtifactsShouldContain = sentence{
		text:        `job "{string}" artifacts should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the job's artifacts archive on first use, then checks it as the entries table of an archive does; every member of a matrix job is checked. GitLab only.",
		example: `job "build" artifacts should contain:
  | entry        | size |
  | dist/app.zip |      |
  | dist/SUMS    | 1KiB |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldContain) },
	}
	sentenceJobArtifactsShouldContainExactly = sentence{
		text:        `job "{string}" artifacts should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the job's artifacts archive as its entries table does, and fails when a file entry matches no row. GitLab only.",
		example: `job "build" artifacts should contain exactly:
  | entry  |
  | dist/* |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldContainExactly) },
	}
	sentenceJobArtifactsShouldNotContain = sentence{
		text:        `job "{string}" artifacts should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the job's artifacts archive matches a row of the table. GitLab only.",
		example: `job "build" artifacts should not contain:
  | entry       |
  | **/*.log    |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldNotContain) },
	}
	sentenceJobArtifactShouldHaveChecksum = sentence{
		text:        `job "{string}" artifact "{string}" should have the ` + algorithmPlaceholder + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it has the digest, computed with the algorithm; the digest is hex, in any case. The name must select one job. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should have the sha256 checksum "{{ .Values.appDigest }}"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldHaveChecksum) },
	}
	sentenceJobArtifactShouldMatchChecksumFile = sentence{
		text:        `job "{string}" artifact "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it against a checksum file, named by its alias or by a URL, as a scenario file's checksum file check does. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should match the checksum file "sums"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.JobArtifactShouldMatchChecksumFile)
		},
	}
	sentenceJobArtifactShouldMatchChecksumArtifact = sentence{
		text:        `job "{string}" artifact "{string}" should match the checksum artifact "{string}"`,
		keyword:     keywordThen,
		description: "Checks the file at the path in the job's artifacts against a checksum file at another path of the same job's artifacts, both downloaded on first use. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should match the checksum artifact "dist/SHA256SUMS"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(s.Tools.JobArtifactShouldMatchChecksumArtifact)
		},
	}
)

var ecosystemPlaceholder = "{enum:" + strings.Join(enumOf(service.PackageEcosystems), ",") + "}"

var (
	sentencePackageShouldExist = sentence{
		text:        `the ` + ecosystemPlaceholder + ` package "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks the registry has the package at exactly that version: groupId:artifactId[:extension[:classifier]]:version for Maven (extension jar by default; a -SNAPSHOT version is its newest build), name@version for npm, whose version must be semver. While the registry answers not found it waits, up to registries.<ecosystem>.pull_wait; any other error fails at once. The registry is registries.<ecosystem>.server, else Maven Central, or for npm the one ~/.npmrc names, else registry.npmjs.org.",
		example:     `the maven package "org.example:payments-api:1.4.0" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.PackageShouldExist) },
	}
	sentenceNoPackageShouldExist = sentence{
		text:        `no ` + ecosystemPlaceholder + ` package "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks, once, that the registry does not have the package at that version.",
		example:     `no npm package "@example/payments-ui@1.4.0-rc.1" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.PackageShouldNotExist) },
	}
	sentencePackageIsDownloaded = sentence{
		text:        `the ` + ecosystemPlaceholder + ` package "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits for the package as the existence check does, then downloads its file (a Maven artifact, an npm tarball) as a scenario file named by the alias, keeping the registry's file name, so the archive and checksum sentences apply to it. The file is verified while it downloads: against Maven's .sha512, .sha256 or .sha1 file, the first the registry has, or npm's dist.integrity. A package the scenario has downloaded is reused, unless its SNAPSHOT has a newer build.",
		example:     `the maven package "org.example:payments-api:jar:1.4.0" is downloaded as "api"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.PackageIsDownloaded) },
	}
)

var (
	sentenceFileShouldContain = sentence{
		text:        `file "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file named by the alias contains the text.",
		example:     `file "changelog" should contain "## 1.4.0"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldContain) },
	}
	sentenceFileShouldNotContain = sentence{
		text:        `file "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file does not contain the text.",
		example:     `file "changelog" should not contain "SNAPSHOT"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldNotContain) },
	}
	sentenceFileShouldMatch = sentence{
		text:        `file "{string}" should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file matches the regular expression (Go RE2, unanchored).",
		example:     `file "changelog" should match "## \d+\.\d+\.\d+"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldMatch) },
	}
	sentenceFileShouldNotMatch = sentence{
		text:        `file "{string}" should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file does not match the regular expression.",
		example:     `file "changelog" should not match "(?i)todo"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldNotMatch) },
	}
)

var (
	sentenceImageShouldExist = sentence{
		text:        `the image "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks the registry has the image, a reference with a tag or a digest (an image with neither is refused: there is no implicit latest). Only the registry is asked, with the host's credentials (Docker's config.json and credential helpers, Podman's auth.json); no daemon is needed. While the registry answers not found it waits, up to registries.container.pull_wait.",
		example:     `the image "registry.example.com/payments-api:1.4.0" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldExist) },
	}
	sentenceNoImageShouldExist = sentence{
		text:        `no image "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks, once, that the registry does not have the image.",
		example:     `no image "registry.example.com/payments-api:1.4.0-rc.1" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldNotExist) },
	}
	sentenceImageShouldHaveLabels = sentence{
		text:        `the image "{string}" should have the labels {table}`,
		keyword:     keywordThen,
		table:       service.LabelsTable,
		description: "Checks the image's config has each label of the table with its value, for the platform registries.container.platform names (the host's linux architecture by default). The label column is required.",
		example: `the image "registry.example.com/payments-api:1.4.0" should have the labels:
  | label                            | value |
  | org.opencontainers.image.version | 1.4.0 |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldHaveLabels) },
	}
	sentenceImageShouldBeImage = sentence{
		text:        `the image "{string}" should be the image "{string}"`,
		keyword:     keywordThen,
		description: "Checks both references have the same digest as published, an index's for a multi-arch tag: a tag that points at the same image as another.",
		example:     `the image "registry.example.com/payments-api:latest" should be the image "registry.example.com/payments-api:1.4.0"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldBeImage) },
	}
	sentenceImageDigestIsSaved = sentence{
		text:        `the image "{string}" digest is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the image's digest as published (sha256:…), an index's for a multi-arch tag, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `the image "registry.example.com/payments-api:1.4.0" digest is saved as "apiDigest"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ImageDigestIsSaved) },
	}
)

var (
	sentenceFileIsRun = sentence{
		text:        `file "{string}" is run`,
		keyword:     keywordWhen,
		description: "Runs the scenario file named by the alias as a program, made executable, in a new empty folder, with stdin closed and only PATH, HOME, TMPDIR, LANG, LC_ALL and execution.commands.environment from the host's environment. Its exit code, output and error output become the last result; it fails only when it cannot start, an output exceeds execution.commands.max_output or the scenario ends.",
		example:     `file "cli" is run`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter1(s.Tools.FileIsRun))
		},
	}
	sentenceFileIsRunWithArguments = sentence{
		text:        `file "{string}" is run with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the scenario file as the sentence without arguments does, with the arguments, each quoted, between brackets.",
		example:     `file "cli" is run with the arguments ["--version"]`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.FileIsRun) },
	}
	sentenceJarIsRun = sentence{
		text:        `jar "{string}" is run`,
		keyword:     keywordWhen,
		description: "Runs the scenario file named by the alias with java -jar, as a file is run: $JAVA_HOME/bin/java when execution.commands.environment passes JAVA_HOME, else java on PATH; a missing java fails, naming it.",
		example:     `jar "api" is run`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter1(s.Tools.JarIsRun))
		},
	}
	sentenceJarIsRunWithArguments = sentence{
		text:        `jar "{string}" is run with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the jar as the sentence without arguments does, with the arguments, each quoted, between brackets.",
		example:     `jar "api" is run with the arguments ["--spring.main.web-application-type=none", "--version"]`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.JarIsRun) },
	}
	sentenceExitCodeShouldBe = sentence{
		text:        `the exit code should be {int}`,
		keyword:     keywordThen,
		description: "Checks the exit code of the last run, a file's, a jar's or a container's. It fails when nothing has run yet.",
		example:     "the exit code should be 0",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ExitCodeShouldBe) },
	}
	sentenceOutputShouldContain = sentence{
		text:        `the output should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run contains the text.",
		example:     `the output should contain "1.4.0"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldContain) },
	}
	sentenceOutputShouldNotContain = sentence{
		text:        `the output should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run does not contain the text.",
		example:     `the output should not contain "ERROR"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldNotContain) },
	}
	sentenceOutputShouldMatch = sentence{
		text:        `the output should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run matches the regular expression (Go RE2, unanchored).",
		example:     `the output should match "v?\d+\.\d+\.\d+"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldMatch) },
	}
	sentenceOutputShouldNotMatch = sentence{
		text:        `the output should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run does not match the regular expression.",
		example:     `the output should not match "(?i)exception"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldNotMatch) },
	}
	sentenceErrorOutputShouldContain = sentence{
		text:        `the error output should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run contains the text.",
		example:     `the error output should contain "deprecated"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldContain) },
	}
	sentenceErrorOutputShouldNotContain = sentence{
		text:        `the error output should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run does not contain the text.",
		example:     `the error output should not contain "panic:"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldNotContain) },
	}
	sentenceErrorOutputShouldMatch = sentence{
		text:        `the error output should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run matches the regular expression (Go RE2, unanchored).",
		example:     `the error output should match "WARN\s+\w+"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldMatch) },
	}
	sentenceErrorOutputShouldNotMatch = sentence{
		text:        `the error output should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run does not match the regular expression.",
		example:     `the error output should not match "(?i)error"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldNotMatch) },
	}
)

var (
	sentenceContainerIsRun = sentence{
		text:        `container "{string}" is run from the image "{string}"`,
		keyword:     keywordWhen,
		description: "Runs a container of the image to completion with registries.container.provider (docker or podman), pulling the image first and removing the container after; it gets none of the host's environment. Its exit code, output and error output become the last result.",
		example:     `container "migrate" is run from the image "registry.example.com/payments-migrations:1.4.0"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter2(s.Tools.ContainerRunsToCompletion))
		},
	}
	sentenceContainerIsRunWithArguments = sentence{
		text:        `container "{string}" is run from the image "{string}" with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs a container of the image as the sentence without arguments does, passing the arguments, each quoted, between brackets, to its entrypoint.",
		example:     `container "migrate" is run from the image "registry.example.com/payments-migrations:1.4.0" with the arguments ["--dry-run"]`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ContainerRunsToCompletion) },
	}
	sentenceContainerIsStarted = sentence{
		text:        `container "{string}" is started from the image "{string}"`,
		keyword:     keywordWhen,
		description: "Starts a container of the image in the background, pulling the image first, named by the alias within the scenario; it gets none of the host's environment and is removed, with its volumes, when the scenario ends.",
		example:     `container "db" is started from the image "postgres:16"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.ContainerStartsInBackground) },
	}
	sentenceContainerRuns = sentence{
		text:        `container "{string}" runs ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the command, each word quoted, between brackets, inside a container the scenario started, named by its alias; an alias the scenario has not started fails, naming it. Its exit code, output and error output become the last result.",
		example:     `container "db" runs ["pg_isready", "-U", "postgres"]`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Tools.CommandRunsInContainer) },
	}
)
