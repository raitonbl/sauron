+++
title = "TLS and proxy settings for every request"
description = "The CLI shall apply `http.tls` and `http.proxy` to every request it makes, adding `ca_file` to the system roots and, when `proxy.url` is set, replacing the environment's proxy settings."
weight = 31

[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-031"
area = "configuration"
priority = "unset"
status = "implemented"
+++

Behind a corporate CA or proxy you set them once for every request. Without `proxy.url`, `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` apply. `insecure_skip_verify: true` turns verification off and logs a warning at startup.

## Acceptance

- Given `http.tls.ca_file` naming the CA that signed a server's certificate, when a request reaches that server, then the connection is trusted.
- Given `http.proxy.url`, when a request goes out, then it goes through that proxy whatever `HTTP_PROXY` says.

{% <deep title="Source"> %}
The behaviour and its exact values are stated in the CLI README under [Configuration](https://github.com/Delfimarime/sauron/blob/main/cli/README.md#configuration).
{% </deep> %}
