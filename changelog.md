# change Log

> git tag     # to list the tags
> git tag -a v1.0 -m "Release version 1.0"
> git push origin --tags
> git push origin v1.0

## 1.1

- major rewrite

### 1.1.2

- removed `sel = append(sel, options.Preloads...)` from generic.query-helpers.DebugPreloadSelect
- changed from . to - for file separtaion, to use `.` for naming functions inside files

### 1.1.3

- [x] add getKeys and getValues to the util/set fucntions
- [x] add clause.Returning{} for the add function
- [x] add the error to the huma Greturn funciton, which takes ...err params

### 1.1.6

- added add multiple vals to set and remove multiple vals from set
- added more colors and functions to logger.
- added firebase service with push notification service

## 1.1.42
- added middleware functions that use generic access verification and revocation
- added generic routes setup function with auth strategy and enabled routes
## 1.1.47

No breaking API changes. Security and hardening release.

- crypto: bcrypt uses `DefaultCost` (old hashes still verify); `util.GenerateRandomString` uses `crypto/rand`.
- db: `NewGormDb` no longer logs the DSN/password; new `NewGormDbE` returns errors; pool settings
  (`SQL_MAX_OPEN_CONNS`, `SQL_MAX_IDLE_CONNS`, `SQL_CONN_MAX_LIFETIME_SEC`, `SQL_CONN_MAX_IDLE_TIME_SEC`,
  zero = default), ping on connect, UTC `NowFunc`, quoted Postgres DSN.
- upload: `SafeJoin`/`UploadPath` stop path traversal on disk storage; sniffed content types; active content (HTML, SVG, XML, JS) is blocked by default, `StrictContentTypes` opts into an allowlist
  (HTML/SVG blocked, opt in with `AllowContentTypes`); size enforced on bytes read; empty/short file
  detection fixed; file rewound after sniffing.
- pagination: `GetPagiValues` clamps limit to 1..100 and page >= 1, honours `AllowedSort`, validates
  sort column and direction.
- generic: a half-set `AuthKey`/`AuthVal` now fails the query with `ErrAuthScopeIncomplete` instead of
  dropping tenant scoping.
- server: fiber timeouts, body limit, security headers, `X-Request-ID`, no credentials with `*` CORS,
  `/version` no longer returns CORS origins, `ListenE()` (fiber, gin); gin no longer forces debug mode.
- middleware: a failing revocation check now rejects the request (fail closed).
- email: CR/LF stripped from SMTP headers, RFC 2047 subjects, dial timeout.
- new: `src/server/ratelimit` opt-in rate limiter (429, `Retry-After`, `RateLimit-*` headers).
- docs: `ARCHITECTURE.md`.
- Behaviour notes: uploads sniffed as HTML, SVG, XML or JavaScript are now rejected (opt back in with `AllowContentTypes`); `GetPagiValues` caps limit at 100.
