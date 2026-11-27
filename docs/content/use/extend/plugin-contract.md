+++
title = "The plugin contract"
description = "What Sauron and a plugin agree on: the schema of its settings, the protocol with its handshake and the order of its calls, and how the SDK is versioned and released."
weight = 2
aliases = ["extend/settings/", "extend/protocol/", "extend/versioning/", "extend/plugin-contract/"]

[extra]
kind = "narrative"
audience = ["plugin-author", "developer"]
level = "detail"
+++

Sauron starts a plugin as a separate process and talks to it over gRPC. With the SDK you never write this part: `Serve` does. This page tells you what happens, in what order, for a plugin written in Go or in any other language.

{% <devlab.callout type="tip" title="Takeaways"> %}
- A plugin's `Factory` returns its settings schema, and an empty schema takes no settings.
- A host and a plugin of different protocol versions are refused at the handshake.
- Sauron reads a plugin's sentences and settings schema first, with no settings; only a run configures it.
{% </devlab.callout> %}

## What you need

- A plugin with a `Factory`, as in [A minimal plugin](@/use/extend/building-a-plugin.md#a-minimal-plugin).
- A Go module for your plugin.

## Settings schema {#settings-schema}

A plugin declares every setting it takes, and Sauron checks the plugin's settings against it before it sends them (the configuration's `plugins.<name>.settings` and the environment variables that set them: the CLI's [configuration](@/use/configuration.md#configuration)).

```go
func (factory) Schema() extension.Schema {
	return extension.Schema{
		"url":     {Type: extension.TypeString, Required: true, Description: "The registry."},
		"retries": {Type: extension.TypeNumber},
		"hosts":   {Type: extension.TypeStringList},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"user":  {Type: extension.TypeString, Required: true},
			"token": {Type: extension.TypeString, Required: true, Sensitive: true},
		}},
	}
}
```

- **A `Schema`** maps each attribute's name to its `Attribute` (`Type`, `Required`, `Sensitive`, `Description`, and `Attributes` for an object), at every level. A name is `[a-z][a-z0-9_]*`, because Sauron reads the keys of `settings` in lower case and splits them on dots. A setting's dotted path (`auth.token`) is the `Key` of a `SettingError` that names a setting. Sauron's diagnostics use it too, except for a list item, keyed by its index (`hosts[1]`), and a variable's value that does not parse or sets a list, keyed by the variable (`SAURON_PLUGIN_VAULT_RETRIES`).
- **The types and what `New` receives** in `Configuration.Settings`: `TypeString` a `string`, `TypeNumber` a `float64`, `TypeBool` a `bool`, `TypeStringList` a `[]any` of strings, `TypeObject` a `map[string]any`. An absent optional attribute is absent from the map; there are no defaults.
- **`Required`** means present, not non-empty: an empty string or list is present, so a check for an empty value is `New`'s. It is checked when the object holding the attribute is present: the settings themselves always are, and so is a required object, whose members are checked whether any is set or not and which `New` receives empty when none is. So an optional object may have required members, and a required object whose members are all sensitive passes `sauron validate` without credentials.
- **`Sensitive`** marks a secret, which Sauron takes only from the environment and masks in its outputs. Only a string, a number or a bool may be sensitive.
- **`Serve` refuses**, when the plugin starts, a schema with an attribute that has no type or one it does not know, a name that breaks the rule, a sensitive list or object, an object with no attributes, or attributes on anything but an object, and two settings that read one environment variable, which Sauron would refuse at every start. Each fault is one line: every fault of each attribute, in the order of the paths, such as `schema: attribute "hosts": a list of strings cannot be sensitive`, then each shared variable, such as `schema: attributes "auth.token" and "auth_token" read one variable, SAURON_PLUGIN_<NAME>_AUTH_TOKEN`. Sauron refuses the same schema from a plugin written in another language (`protocol.DecodeSchema`).
- **`New` may still refuse** settings the schema allows, with a `SettingError`: a URL that does not parse, two settings that exclude each other.
- **On the wire** the schema is `CapabilitiesResponse.schema`, a map of the proto `Attribute`, read once after the handshake with the sentences.

### Let the operator set them

In the configuration, the operator declares the plugin under `plugins` and gives its settings:

```yaml
apiVersion: sauron.delfimarime.github.io/v1alpha1
kind: Configuration
spec:
  plugins:
    vault:
      file: vault.plugin   # absolute, or relative to <home>/plugin/
      settings:            # optional; checked against the plugin's schema
        url: https://vault.local
        retries: 3
        hosts: [a.local, b.local]
```

A string, a number or a bool setting can also come from `SAURON_PLUGIN_<NAME>_<PATH>`: the plugin's name and the setting's dotted path in upper case, so `vault`'s `auth.token` is `SAURON_PLUGIN_VAULT_AUTH_TOKEN`. The variable wins over the file. A list is set only in the configuration.

A sensitive setting is the exception to the file: it comes only from its variable, and one found in the configuration is refused. Sauron adds every sensitive value it meets to its mask, so it reads `***` in its outputs.

### What the check says

Sauron checks the settings an operator gave it against the schema before it sends them, so most mistakes fail at the start of a command, with a message that names the setting and never its value.

Sauron reports every failure at once, before it reads any feature file: the variables' first, then each plugin's settings, by dotted path. A diagnostic names paths, types and variables, such as `auth.tokn: unknown attribute` or `auth.url: is required`.

`run` and `validate` run this check. `run` then configures each plugin with the checked settings; `validate` configures none, so there a required sensitive setting may be absent. `sauron vocabulary` checks no setting and reads no variable. Every rule of `plugins` is in [Configuration](@/use/configuration.md#configuration).

## Protocol {#protocol}

- **`plugin-sdk/protocol`** is what Sauron and a plugin agree on: `Handshake` (protocol version 5), `Kind`, `Propagator`, the generated `extensionpb`, and the host's half of the codec (`EncodeRequest`, `DecodeResponse`, `DecodeSchema`).
  - Version 3 moved the sentences before `Configure`; version 4 renamed the proto package to `sauron.extension.v1`, which changes every gRPC method path; version 5 adds the settings schema to the `Capabilities` response (`Factory.Schema`). A host of another version is refused at the handshake (`incompatible API version … Plugin version: 5, Client versions: [2]`).
  - Arguments travel as the typed `Argument` message (a `oneof` per parameter type, `google.protobuf.Duration`/`Timestamp`, `Table` as header plus rows, `DocString` with its media type, any `encoding.TextMarshaler` as text); `Request.Arguments` holds them decoded, a list as `[]any`.
- **The order of the calls**, as Terraform reads a provider's schema before it configures it:
  1. after the handshake, Sauron calls `Capabilities`, which `Serve` answers from the `Factory` (the sentences and the schema), with no settings; every command that needs the sentences (`run`, `validate`, `vocabulary`) does this;
  2. Sauron checks the plugin's settings against the schema, with no call to the plugin (the CLI's [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md) says which commands do);
  3. only to run scenarios, Sauron calls `Configure` once with the checked settings and the trace broker ID, which calls the `Factory`'s `New`; settings it rejects come back as diagnostics;
  4. the operations answer `FailedPrecondition` until `Configure` has succeeded.
- **Plugin traces are relayed through Sauron** (Sauron's half is in the CLI's [Hosting plugins](@/architecture/containers/sauron-cli/hosting-plugins.md)):
  - On the plugin side, `Configure` dials the broker ID Sauron sent (`ConfigureRequest.trace_broker_id`) and installs the relay (`internal/relay`). Its exporter sends each span as it ends, with no retries.

### An operation

An operation is any RPC with the signature `rpc Name(sauron.extension.v1.OperationRequest) returns (sauron.extension.v1.OperationResponse)`, in a service of its own. A sentence names its operation by its full path, such as `/acme.registry.v1.RegistryService/ImageShouldExist`, and Sauron invokes that path. The request carries the scenario's values, its Git ref, its workflow run and its files; the response carries an error, empty when the check held, and the changes the operation made to values and files, applied in order before the step ends. How the SDK serves a call is on [Serving a plugin call](@/architecture/containers/sauron-plugin/serving-a-plugin-call.md).

### Spans and log lines

Sauron serves the OTLP trace service on a broker and sends its ID in `Configure`; the plugin sends each span there as it ends, with no retries, and Sauron ends it on its own span processors. A broker ID of 0 means Sauron records no traces.

A plugin logs with `extension.Logger`, and Sauron's logger writes the lines, so a line carrying a trace id lands in its scenario's `logs.jsonl`. Why a plugin gets none of Sauron's environment is in {{ <ref id="ADR-0015" /> }}.

{% <devlab.details summary="For engineers: the contract"> %}
The SDK's `protocol` package holds the handshake, and its `api/` folder the contract, in [extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto). The contract's package is `sauron.extension.v1`.

[extension.proto](https://github.com/Delfimarime/sauron/blob/main/plugin-sdk/api/sauron/extension/v1/extension.proto) holds every message and field.
{% </devlab.details> %}

## Versioning and releases {#versioning-and-releases}

The plugin SDK has a version of its own, and a plugin chooses the version it builds against. Two things carry a version: the SDK, and the protocol between Sauron and a plugin.

- The SDK's version is the `version` in `plugin-sdk/package.json`.
- A release is the Git tag `plugin-sdk/vX.Y.Z` of that version: Go finds a module in a subdirectory by tags prefixed with its path, so a plugin requires `github.com/delfimarime/sauron/plugin-sdk vX.Y.Z`.
- A change of the protocol version (`protocol.Handshake`, version 5 today) is a new major version of the SDK; while the SDK is at 0.x, a new minor version. A plugin built with one SDK version speaks one protocol version.
- No release workflow exists: tags are made by hand.

The SDK's version and the protocol's are not the same number. The protocol is at version 5, and its version is in the handshake: when Sauron and your plugin speak different versions, the handshake fails before Sauron reads a sentence, with an error such as `incompatible API version … Plugin version: 5, Client versions: [2]`. The protocol's versions so far, and what each changed, are under [Protocol](@/use/extend/plugin-contract.md#protocol).

## What you get

An operator who mistypes a key, gives the wrong type or forgets a required setting learns it from Sauron, at the start, and your `New` only has to refuse what a schema cannot say, such as a URL that does not parse. The reasons for reading the schema before any setting is sent are in {{ <ref id="ADR-0005" /> }}.

A plugin that follows the order above is one Sauron can launch, read, check and run, with the spans of its operations in the scenario's trace.

Your plugin requires a tagged version of the SDK, and its protocol version shows at the handshake when it does not match the host's.
