# 0035 — Trusted proxies: the client's address behind a reverse proxy

2026-12-07 · after M6 phase G · Spec sections 7, 14

## Context

`lifed` limits failed logins (a wrong device token, pairing code or DAV app
password) to 10 a minute per client address, shared by `/api` and `/dav`. It
took the address from the TCP connection. Behind a reverse proxy every
request comes from the proxy, so all clients shared one counter: one device
with a revoked token, or DAVx⁵ with an old password, failing ten times in a
minute would lock every other device out for that minute with HTTP 429. The
request log also showed only the proxy's address. Noticed on 2026-12-07 while
pairing a tablet through Traefik (decision 0034).

## Decision

- A new key, `trusted_proxies` (`LIFED_TRUSTED_PROXIES`, comma-separated):
  IP addresses or networks, no host names; empty by default. `config.Validate`
  rejects anything else.
- `lifed serve` wraps its handler (`auth.TrustedProxies.Wrap`): when a
  request comes from a trusted proxy and carries `X-Forwarded-For`, its
  `RemoteAddr` becomes the client's address. The API, DAV handler, limiter and
  request log then need no change.
- The client's address is found from the right of `X-Forwarded-For` (each
  proxy appends the address it received from): skip the trusted proxies and
  take the first other address. An entry that is not an address stops the
  walk at the hop that wrote it. Entries left of the client's address are
  ignored, since the client can write them.
- From any address not listed, the header is ignored: a client talking to
  `lifed` directly cannot choose the address it is counted under.

## Why

Reading the header only from listed proxies is the usual rule (nginx
`set_real_ip_from`, Traefik `forwardedHeaders.trustedIPs`); believing it from
anyone would let an attacker try passwords without limit by changing the
header. `X-Forwarded-For` rather than RFC 7239 `Forwarded`: every common proxy
sends it, and it is what Traefik, Caddy and nginx are configured with in
setup.md. A middleware in `cmd/lifed` keeps `server/api` and `server/dav`
unaware of proxies; `internal/synctest` and their own tests set `RemoteAddr`
directly as before.

## Tests

`server/auth/proxy_test.go`: parsing, and the address chosen for direct
clients, a client that forges the header, chains of proxies, garbage entries,
ports, IPv6 and v4-mapped addresses. `cmd/lifed/serve_test.go`: ten failed
pairings from one client behind a trusted proxy block that client only; with
no trusted proxy they block every client, as before.
