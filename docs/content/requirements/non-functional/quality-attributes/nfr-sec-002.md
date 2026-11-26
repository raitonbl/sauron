+++
title = "Each credential in its one place"
description = "The CLI shall keep each credential in its one place: it refuses one written in a URL, in a step's header or as a sensitive plugin setting in the configuration, and sends a server's credential to that server only."
weight = 2

[extra]
kind = "requirement"
audience = ["product-owner", "security", "developer"]
level = "detail"
id = "NFR-SEC-002"
area = "credentials"
priority = "must"

[[extra.criteria]]
id = "NFR-SEC-002.1"
given = "`repository.url` of the form `https://user:token@host`"
when = "a command loads the configuration"
then = "it fails with `config: invalid: repository.url: holds credentials: set repository.token`, and the token is not in the message"

[[extra.criteria]]
id = "NFR-SEC-002.2"
given = "a download step with a `Proxy-Authorization` header"
when = "it runs"
then = "it fails saying credentials go in `http.servers`"

[[extra.criteria]]
id = "NFR-SEC-002.3"
given = "`auth.token`, a sensitive setting of the plugin `vault`, under `plugins.vault.settings` in the file"
when = "`sauron run` or `sauron validate` starts"
then = "it fails with `plugin \"vault\": settings: auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN`"

[[extra.criteria]]
id = "NFR-SEC-002.4"
given = "a server with basic credentials that redirects a download to another host"
when = "the step follows the redirect"
then = "the other host gets no `Authorization` header"
+++

Operating safely: a secret in a URL, a feature file or a committed configuration is printed, recorded and shared.

{% <deep title="Source"> %}
The exact values are in the CLI README, under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
