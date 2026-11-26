+++
title = "Archives read safely"
description = "If an archive holds an unsafe entry or expands beyond `archive.max_extracted_size` or `archive.max_entries`, then the CLI shall refuse it."
weight = 4

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-004"
area = "archives"
priority = "should"

[[extra.criteria]]
id = "NFR-SEC-004.1"
given = "an archive with an entry `../evil`, a symbolic or hard link, a device or a named pipe"
when = "a step reads the archive"
then = "the entry is refused"

[[extra.criteria]]
id = "NFR-SEC-004.2"
given = "an archive that expands beyond `archive.max_extracted_size`"
when = "a step reads it"
then = "the step fails"
+++

Operating safely: the archive under test is the output of the pipeline under test, so it is untrusted input.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
