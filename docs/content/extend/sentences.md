+++
title = "Sentences"
description = "How a plugin's sentence is described, quoted and given placeholders, how a custom placeholder type comes from the configuration, and what an operation receives."
weight = 3

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

A sentence is the text a scenario writes, with a placeholder where a value goes. Your plugin declares it and the operation that checks it; Sauron matches the steps of a scenario to it and passes the values to the operation.

{% <takeaways> %}
- Give every sentence a description and an example, or `sauron vocabulary` shows them empty.
- The sentence decides whether a value is quoted; only the text types may be.
- A custom placeholder type is defined by the operator's configuration, and your operation receives its base value.
{% </takeaways> %}

## What you need

A plugin that serves a sentence, such as the one in [A minimal plugin](@/extend/minimal-plugin.md).

## Describe it

- **`Description`** says what the sentence checks, in a sentence or two.
- **`Example`** is a step that matches the sentence, written as in a scenario without its keyword. The example of a sentence with a block ends with the colon, and the block follows on the next lines, indented by two spaces.
- Both are optional on the wire, but without them the sentence shows empty in `sauron vocabulary`.
- A plugin's sentences are always listed with the keyword `Then`: a plugin checks, it does not act.

## Quote a value

The sentence decides whether a value is written between quotes, not its type:

```go
expression.MustParse(`the image "{string}" should be at most {size}`) // the image "alpine" should be at most 512MiB
expression.MustParse(`the tag {string} is pushed`)                    // the tag v1.2.0 is pushed
```

- **Quotes directly around a placeholder** belong to it. A quote on one side only, or away from a placeholder, stays in the sentence's words, and a backslash escapes nothing in a declaration.
- **Only the text types may be quoted:** `{string}`, `{url}`, `{glob}`, `{regexp}` and `{[]string}`. Quoting any other type, such as `"{int}"` or `"{duration}"`, is refused with `cannot be quoted`.
- **A custom placeholder** may be written either way. Sauron, which knows its type, refuses a quoted one whose type is not text.

## Use a custom placeholder

A sentence may name a placeholder type your plugin does not define, such as `{environment}`. The operator defines it in the configuration, under `types`, which the plugin process cannot see:

```yaml
spec:
  types:
    environment:
      type: string
      enum: [dev, staging, prod]
      description: Where a service is deployed.
```

Your plugin declares the sentence and an operation that takes the value:

```go
extension.Capability{
	Expression:  expression.MustParse(`the service is deployed to {environment}`),
	Operation:   "/" + service + "/ServiceIsDeployedTo",
	Description: "Checks the service's last deployment went to the environment.",
	Example:     "the service is deployed to staging",
}

func (d *Deployer) ServiceIsDeployedTo(ctx context.Context, _ extension.Request, environment string) (extension.Response, error)
```

A scenario then writes `Then the service is deployed to staging`.

- **The name** is a lowercase identifier that is no built-in placeholder or block. `{Name}`, `{my-type}` and `{enum}` stay "unknown placeholder" errors.
- **The operation's parameter** must take the value of `{string}`, `{int}`, `{float}` or `{bool}`, since only Sauron knows which. When the plugin starts, `Serve` refuses a parameter that takes none of them, such as a `time.Duration`, a `[]string` or a named string without `UnmarshalText`.
- **What arrives** is the base value, already checked against the type: an invalid value fails the step before the operation is called.
- **Sauron resolves the name** when it launches the plugin, before it configures it. A name the configuration does not define fails the start, and `sauron validate`, naming the plugin and the sentence. {{ <ref id="ADR-0019" /> }} records why custom types come only from the configuration.

## What an operation receives

- **The sentence's values** are the parameters after the `Request`. The SDK converts each to the parameter's type, inside your plugin: a text becomes a `Glob` or a `*regexp.Regexp` when the type implements `encoding.TextUnmarshaler`, and a basic type takes one of the same kind.
- **The scenario's values** come in `Request.Input`, a snapshot, with the Git ref and the workflow run. What an operation sets or unsets, then its `Response.Changes`, travel back in order. There is no other way to change Sauron's values.
- **The scenario's files** come by path, never their content, with their folder. An operation reads a file at its path, and writes one in that folder before naming it with `SetFile`.

{% <deep title="Exact rules: the READMEs"> %}
The source of truth is the READMEs:

- [Describing a sentence](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#describing-a-sentence), [Quoting](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#quoting) and [Custom placeholders](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#custom-placeholders): what a plugin author declares.
- [Packages](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/README.md#packages): the types an operation works with, and the rules of the conversion.
- [The language](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#the-language): the placeholders of Sauron's sentences, quoting and custom placeholders from the operator's side.
- [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration): `types`.
{% </deep> %}
