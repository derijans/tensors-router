# Security and Reverse Proxy

## Intended network scope

The router is intended for intranet use. Do not expose it directly to the public internet.

Prefer a loopback or private-interface bind, restrictive CIDR rules, and a VPN or authenticated reverse proxy for remote access.

## Security profiles

### Secure

`secure` is the default profile.

Tokens are managed in the credential store; see [Tokens and Certificates](Tokens-and-Certificates). Inference keys authorize model APIs. Admin keys authorize management routes, benchmarks, load, unload, and shutdown. Metrics keys (`auth.metrics_keys`) authorize only `GET /router/v1/metrics`, so a Prometheus scraper does not need an admin key; admin keys are accepted there too. A metrics key opens no other route. The cluster token is accepted only under `/router/v1/node/...`.

A non-loopback secure router bind requires at least one inference token and one admin token in the credential store. A non-loopback secure WebUI bind requires `server.admin_token`.

Startup rejects missing router configuration files and known placeholder credential values, such as `change-me`, `secret`, `password`, or values starting with `your-`, `replace-with`, or `example`.

Startup warns, without failing, when a credential is shorter than 16 characters, and when a `secure` router runs with no inference or admin keys. With no keys, every route on the loopback bind is open to any local process.

### Trusted LAN

`trusted_lan` skips router inference and administration checks and skips WebUI login and CSRF checks.

Three exceptions require an admin token in every profile:

- the MCP endpoint `/router/mcp`; enabling MCP without an admin token is a startup error
- every change of [backend runtimes](#backend-runtimes)
- creating, deleting and revealing router tokens, also for slaves through their master, as soon as the router that is asked has an admin token

Without the third rule, everybody in the network could create an admin token and use it for the other two. On a master or standalone router, the first admin token can be created without one, so create it before others can reach the router. A slave has no such exception: its first admin token comes from the master or from `tensors-router security token create`.

It does not disable cluster authentication, CIDR checks, managed backend isolation, header filtering, body limits, or transport memory limits.

Use this profile only on a network where every permitted client is trusted with administration access.

## Backend runtimes

Installing a backend runs a program on the node, so the routes under `/router/v1/site/backend-runtimes` are stricter than the other management routes:

- **Admin token in every profile:** every change needs an admin token, also in `trusted_lan`. The router checks it itself. Reading the overview and the history follows the profile. If the router has no admin token yet, create one on the Security tab.
- **Rights of `backend.management_dir`:** programs run from this folder, so only the account of the router may write to it. See [Folder for managed backends](Configuration#folder-for-managed-backends).
- **Wrapper programs:** `wrapper_path` names any program on the node, which then runs instead of the backend. Only an admin can change it. The router checks that it can be started, not what it does, so give write access to that file only to people you trust.
- **Links without a SHA-256:** whoever controls such a link decides which program is installed. Every install needs a confirmation. See [Direct links](Backend-Runtimes#direct-links).
- **WebUI:** in `secure`, a logged-in user acts with `router.token`. In `trusted_lan` the WebUI has no login, so it does not lend its own token. The user has to supply an admin token, which the browser sends as `X-Router-Admin-Token`. The WebUI turns it into the bearer token for the router, and neither logs it nor passes it on to backends.
- **Cluster:** the cluster token lets a master install programs on its slaves. A slave refuses that with `backend.force_disable_backend_management: true` in its `config.yaml`. Slaves cannot manage their master. Use `https` between nodes, otherwise the cluster token can be read on the network.

## Credential separation

Use independent values for:

- router inference keys
- router admin keys
- router metrics keys
- WebUI admin token
- cluster token

Do not reuse example or placeholder values. Do not put credentials in public URLs, documentation, or `.kcpps` files.

## CIDR enforcement

`server.allowed_cidrs` evaluates the direct peer address. The router does not use `X-Forwarded-For` to make access-control decisions.

The default allowlist is loopback plus the private ranges `10.0.0.0/8`, `172.16.0.0/12`, and `192.168.0.0/16`. The default bind is loopback, so the private ranges only matter after `server.bind` is changed to a non-loopback address. Set `server.allowed_cidrs` explicitly to narrow it to the hosts that need access.

When a reverse proxy is used, allow the proxy address and enforce original-client policy at the proxy.

## Managed backend isolation

Managed backend URLs must resolve to loopback addresses. Backend `extra_args` cannot override managed host and port values.

The management WebUI and backend interfaces use different listeners and origins. Cross-origin backend UI access uses temporary tickets rather than forwarding management credentials.

## Reverse proxy

Example Nginx route for model APIs:

```nginx
location /v1/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_buffering off;
    proxy_read_timeout 600s;
    proxy_send_timeout 600s;
}
```

Streaming uses server-sent events. Disable response buffering and allow timeouts long enough for model loading and generation.

If the router is mounted under a path prefix, strip that prefix before forwarding.

Terminate public TLS at the reverse proxy, or let the router serve an API certificate on its API port (see [Tokens and Certificates](Tokens-and-Certificates.md#api-certificate-and-cluster-port)). Keep the router on loopback or a private interface and apply authentication at both layers when the deployment requires it.

## WebUI certificates

The WebUI serves HTTPS directly. When it manages its router, it serves the router's active API certificate; see [Tokens and Certificates](Tokens-and-Certificates.md#webui-listener). Without an active API certificate, or with an external router, configure certificate files for a trusted certificate, or allow it to generate a local self-signed certificate.

Use `server.cert_hosts` for browser-facing names or addresses that cannot be inferred from local interfaces. Use `server.backend_ui_public_url` when the backend UI listener has a different external origin due to NAT or proxying.
