# Security policy

## Supported versions

Security fixes go into the latest release and the `main` branch.

## Reporting a vulnerability

Please do not open a public issue. Use GitHub's private reporting instead:
**Security → Report a vulnerability**
(<https://github.com/pakistan-data/hijri/security/advisories/new>).

Include what you found, how to reproduce it, and the version (`GET /v1/meta`
reports it). This is a volunteer project: we aim to acknowledge a report within
7 days and to ship a fix or mitigation for a confirmed issue within 30 days.

## Scope

In scope:

- the API server (`cmd/server`), including request parsing and caching headers;
- the runtime refresh (`OVERRIDES_URL` / `OVERRIDES_TOKEN`): URL validation,
  token handling, and anything that could make it accept bad data;
- the watcher and its workflow: feed text is untrusted input, so markdown or
  shell injection into pull requests, issues or logs counts;
- the data pipeline: a way to get a wrong month start merged or served.

Out of scope:

- A month start you believe is wrong. Open a *Data correction* issue instead.
- Volumetric denial of service against a deployment you do not run. The server
  has no built-in rate limiting; see the README for how to front it.
