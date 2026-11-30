+++
title = "Build a plugin"
description = "Write a minimal plugin with the plugin SDK, declare it in a configuration, check its sentence and its settings, and run it."
weight = 20

[extra]
kind = "tutorial"
audience = ["plugin-author", "developer"]
+++

In this tutorial you write a plugin with the plugin SDK, then declare, check and run it: a binary that you build once, and that an operator declares under `plugins`. Its sentences are in `sauron show vocabulary`, and a scenario uses them like any other.

## Objectives

- Write a plugin with one sentence, checked by one operation, and one required setting.
- Declare its binary in a configuration and write a scenario with its sentence.
- Check that `sauron show vocabulary` lists the sentence and that `sauron validate` checks the settings.
- Run the scenario, so that Sauron calls the operation.

## Before you begin

- The plugin SDK, the Go module `github.com/raitonbl/sauron/plugin-sdk`.
- A `sauron` binary, to declare the plugin in its configuration and run your scenarios.
- A configuration that names a repository and an engine, to declare the plugin in.
- A Go module for your plugin.

## Write the plugin {#a-minimal-plugin}

{% raw %}
One sentence, `the greeting "{string}" should be polite`, checked by one operation, with one required setting:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

const service = "acme.greeter.v1.GreeterService"

type factory struct{}

func (factory) Capabilities() []extension.Capability {
	return []extension.Capability{{
		Expression:  expression.MustParse(`the greeting "{string}" should be polite`),
		Operation:   "/" + service + "/GreetingShouldBePolite",
		Description: "Checks the greeting starts with the configured salutation.",
		Example:     `the greeting "Good morning, Ada" should be polite`,
	}}
}

func (factory) Schema() extension.Schema {
	return extension.Schema{
		"salutation": {Type: extension.TypeString, Required: true, Description: "How a polite greeting starts."},
	}
}

func (factory) New(_ context.Context, cfg extension.Configuration) (extension.Extension, error) {
	salutation, _ := cfg.Settings["salutation"].(string)
	if salutation == "" {
		return nil, &extension.SettingError{Key: "salutation", Err: errors.New("is empty")}
	}
	return &Greeter{salutation: salutation}, nil
}

type Greeter struct {
	salutation string
}

func (*Greeter) Close() error { return nil }

func (g *Greeter) GreetingShouldBePolite(_ context.Context, _ extension.Request, greeting string) (extension.Response, error) {
	if !strings.HasPrefix(greeting, g.salutation) {
		return extension.Response{Error: fmt.Errorf("%q does not start with %q", greeting, g.salutation)}, nil
	}
	return extension.Response{}, nil
}

func main() {
	if err := extension.Serve(context.Background(), factory{}, extension.WithService(service, (*Greeter)(nil))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

- The sentences are the `Factory`'s `Capabilities`: static, the same whatever the settings, so Sauron reads them before it sends any. `New` receives the settings only when Sauron runs scenarios (`Configure`).
- The `Schema` declares `salutation` a required string, so Sauron refuses settings without it, or with it of another type, before it calls `Configure`. Required means present, so an empty `salutation` passes that check, and `New` refuses it with its own `SettingError`: every greeting starts with the empty string.
- `WithService` serves `GreetingShouldBePolite` as the RPC `/acme.greeter.v1.GreeterService/GreetingShouldBePolite`, the path the `Capability` names; the `{string}` value arrives as the `greeting` parameter.
- `Serve` checks every capability against the services when the plugin starts: one whose operation's parameters cannot take its sentence's values (`expression.Accepts`) makes it return at once, naming the sentence. A `Schema` that breaks its rules ([Settings schema](@/reference/plugin-contract.md#settings-schema)) does the same.
- A check that does not hold returns its failure in `Response.Error`, which fails the step.
- Built with `go build`, the binary is declared in Sauron's configuration:

  ```yaml
  apiVersion: sauron.raitonbl.github.io/v1alpha1
  kind: Configuration
  spec:
    plugins:
      greeter:
        file: greeter
        settings:
          salutation: Good morning
  ```
{% endraw %}

The sentence passes when the greeting starts with the configured salutation. It is the plugin that {{ <ref id="FEAT-05" /> }} shows from the operator's side.

## Declare it

Put the binary where `file` points: a `file` that is not absolute is relative to `<home>/plugin/`. Put `plugins` under the `spec` of your configuration, beside its `repository` and `engines`, then write a scenario with the sentence:

```gherkin
Feature: Greetings

  Scenario: A greeting is polite
    Then the greeting "Good morning, Ada" should be polite
```

## Check it

`sauron show vocabulary --format yaml` lists the sentence with the description and the example you gave it, the plugin's name as its source, and its placeholder as a parameter. This is its entry under `spec.sentences`:

```yaml
    - keyword: Then
      text: the greeting "{string}" should be polite
      description: Checks the greeting starts with the configured salutation.
      example: the greeting "Good morning, Ada" should be polite
      source: greeter
      parameters:
        - name: string
          type: string
```

`sauron validate greeting.feature` launches the plugin, checks its settings against the schema and gives the file its verdict:

```
OK
```

Without `salutation` under `settings`, it fails before it reads any feature file:

```
Error: start: plugin "greeter": settings: salutation: is required
```

## Run it

`sauron run greeting.feature <report-dir>` configures the plugin with `salutation` and calls the operation for the step. A greeting that does not start with `Good morning` fails the step with the error the operation returns.

The settings a plugin takes, their types, sensitive settings, the `SAURON_PLUGIN_*` variables and the check Sauron makes on them are under [Settings schema](@/reference/plugin-contract.md#settings-schema).

## What's next

- [Plugins](@/concepts/plugins.md), how Sauron starts a plugin and calls it.
- [Plugin SDK](@/reference/plugin-sdk.md), the SDK's packages, and how a sentence is described, quoted and given a custom placeholder.
- [Plugin contract](@/reference/plugin-contract.md) holds the schema of a plugin's settings, the protocol call by call and how the SDK is versioned.
- [Sauron plugin](@/concepts/architecture/sauron-plugin/_index.md) shows the plugin in the architecture.
- [Serving a plugin call](@/concepts/architecture/sauron-plugin/serving-a-plugin-call.md) follows one operation from the matching step to the applied response.
