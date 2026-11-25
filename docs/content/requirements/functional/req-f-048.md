+++
title = "Archive formats detected by content"
description = "The CLI shall detect an archive's format from its bytes, never its extension, brotli aside, which may need a `*.br` name, and refuse a file of no supported format, listing the formats it tried."
weight = 48

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-048"
area = "artifacts"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/archive/archive_test.go: TestArchiverDetect",
  "cli/internal/integration/builtin/toolkit_archives_test.go: TestToolkitArchiveFormats",
]
+++

A jar, a `.tgz` or a renamed zip is read the same way whatever its name. The formats are the zip family and tar, and tar or a single file compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli. Brotli has no magic number: it is recognised from its first bytes when they inflate to at least 1KiB; otherwise, as with an incompressible content, only a file named `*.br` is taken for brotli, once its first 64KiB inflate without a decoding error.

## Acceptance

- Given a zip file whose name has no zip extension, when a step checks its entries, then it is read as a zip.

## Verification

`TestArchiverDetect` and `TestToolkitArchiveFormats` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
