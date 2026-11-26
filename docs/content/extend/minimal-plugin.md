+++
title = "A minimal plugin"
description = "Build the SDK README's plugin, one sentence checked by one operation with one required setting, declare it in the configuration, and see Sauron validate it."
weight = 2

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

The plugin of this page has one sentence, `the greeting "{string}" should be polite`, and one required setting, `salutation`. The sentence passes when the greeting starts with the configured salutation. It is the plugin that {{ <ref id="FEAT-05" /> }} shows from the operator's side.

{% <takeaways> %}
- A plugin declares its sentences and the schema of its settings, and builds itself from the settings it receives.
- Sauron reads the sentences and the schema before it sends any setting, and refuses settings the schema does not allow.
- A check that does not hold returns its failure in the response, which fails the step.
{% </takeaways> %}

## What you need

- The plugin SDK in your Go module. [What a plugin is](@/extend/concepts.md) says what it gives you.
- A `sauron` binary and a configuration that names a repository and an engine.

## The plugin

{% raw %}
```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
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
{% endraw %}

## What it does

- **The sentences** are the `Factory`'s `Capabilities`: static, the same whatever the settings, so Sauron reads them before it sends any. `New` receives the settings only when Sauron runs scenarios.
- **The schema** declares `salutation` a required string. Sauron refuses settings without it, or with it of another type, before it configures the plugin. Required means present, so an empty `salutation` passes that check, and `New` refuses it with its own `SettingError`.
- **The operation** `GreetingShouldBePolite` is served as the call `/acme.greeter.v1.GreeterService/GreetingShouldBePolite`, the path the `Capability` names. The `{string}` value arrives as the `greeting` parameter.
- **When the plugin starts,** `Serve` checks every capability against the services. A sentence whose operation cannot take its values makes it return at once, naming the sentence.
- **A check that does not hold** returns its failure in `Response.Error`, which fails the step.

## Declare it

Build the binary with `go build`, put it where `file` points, and declare it. A `file` that is not absolute is relative to `<home>/plugin/`:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    greeter:
      file: greeter
      settings:
        salutation: Good morning
```

Put `plugins` under the `spec` of your configuration, beside its `repository` and `engines`, then write a scenario with the sentence:

```gherkin
Feature: Greetings

  Scenario: A greeting is polite
    Then the greeting "Good morning, Ada" should be polite
```

## Check it

`sauron vocabulary --format yaml` lists the sentence with the description and the example you gave it, the plugin's name as its source, and its placeholder as a parameter. This is its entry under `spec.sentences`:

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
ok       greeting.feature (1 scenarios)
```

Without `salutation` under `settings`, it fails before it reads any feature file:

```
Error: start: plugin "greeter": settings: salutation: is required
```

## Run it

`sauron run greeting.feature <report-dir>` configures the plugin with `salutation` and calls the operation for the step. A greeting that does not start with `Good morning` fails the step with the error the operation returns.

A plugin's settings, their types, sensitive settings, the `SAURON_PLUGIN_*` variables and the check Sauron makes on them are on the [Settings](@/extend/settings.md) page.

{% <deep title="Exact rules: the READMEs"> %}
The source of truth is the READMEs:

- [A minimal plugin](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#a-minimal-plugin): the plugin and what each part does.
- [Commands and flags](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#commands-and-flags): `run`, `validate` and `vocabulary`.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `plugins`, where `file` is looked up and what the check reports.
- [The vocabulary](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-vocabulary): what the command lists for a plugin's sentence.
{% </deep> %}
