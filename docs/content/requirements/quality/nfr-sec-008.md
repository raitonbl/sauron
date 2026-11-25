+++
title = "Archive expansion bounded"
description = "The CLI shall bound what an archive may expand to by `archive.max_extracted_size` and `archive.max_entries`, counted on the bytes actually read, and refuse an oversized decoder window before allocating it."
weight = 8

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-008"
area = "archives"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/builtin/archive/archive_test.go: TestArchiverBudget",
  "cli/internal/integration/builtin/archive/codecs/mholt_test.go: TestLibraryWindowMax",
]
+++

The limits are checked on what is read, never on the sizes an archive declares, and a zstd window or an xz dictionary over its cap is refused with an error naming the cap.

## Acceptance

- Given an archive that expands beyond `archive.max_extracted_size`, when a step reads it, then the step fails.

## Verification

`TestArchiverBudget` and `TestLibraryWindowMax` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
