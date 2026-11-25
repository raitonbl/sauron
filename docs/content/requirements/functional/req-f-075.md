+++
title = "Plugin sentences in the vocabulary"
description = "The CLI shall list each plugin sentence with the keyword `Then`, the plugin's name as its source, and the description and example the plugin gives."
weight = 75

[extra]
kind = "requirement"
audience = ["product-owner", "plugin-author", "developer"]
level = "detail"
id = "REQ-F-075"
area = "plugins"
priority = "unset"
status = "verified"
verified_by = [
  "cli/internal/integration/plugin/registry_test.go: TestGrpcRegistryDefinitions",
  "cli/internal/usecase/vocabulary_use_case_test.go: TestVocabularyUseCaseExecuteDescribesEachSentence",
]
+++

Plugin sentences appear beside Sauron's own, and you can filter them by plugin. A plugin checks, it does not act, so its sentences are always `Then`; one with no description or example shows them empty.

## Acceptance

- Given a plugin `deployer` with one sentence, when you list the vocabulary, then the sentence appears as `Then` with the source `deployer`.

## Verification

`TestGrpcRegistryDefinitions` and `TestVocabularyUseCaseExecuteDescribesEachSentence` check it; the files are listed under "Verified by".

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Plugins](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#plugins-internalintegrationplugin) and the SDK README under [Describing a sentence](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#describing-a-sentence).
{% </deep> %}
