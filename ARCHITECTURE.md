# Architecture

`github.com/birukbelay/gocmn` is a shared Go library (huma v2, Fiber v3, gin, GORM)
imported by several services. There is no `main`; everything lives under `src/`.

## Layout

- `src/base`, `src/consts`, `src/config`: base models, constants, config structs (koanf).
- `src/dtos`, `src/resp_const`: response/pagination DTOs, stable response codes and errors.
- `src/errs`, `src/pgerr`, `src/httpx`: error taxonomy, Postgres SQLSTATE translation, and the
  HTTP problem+json / PATCH / list / conditional-request toolkit (see "Errors and HTTP").
- `src/generic`: generic GORM repository (`query-db*.go`, `query-repository.go`) and
  generic huma controllers. Tenant scoping goes through `Opt.AuthKey`/`Opt.AuthVal`
  (`applyAuthScope`: both or neither, a half-set scope fails closed).
- `src/crypto`: JWT, bcrypt, argon2. `src/util`: pagination helpers, random strings, sets, slugs.
- `src/logger`: logging helpers.
- `src/server`: fiber/gin/huma server bootstrap (`CreateFiber`, `Create`), `middleware`
  (auth, revocation, roles) and `ratelimit` (opt-in limiter).
- `src/provider/*`: integrations: `db` (gorm, redis), `email` (smtp), `upload`
  (disk, s3, cloudinary, firebase), `firebase`, `pushNotification`, `socket_io`, `telemetry`.
- `version`: build info injected by ldflags.

## Conventions

- File naming uses `-` or `.` as separators (`query-db.go`, `upload.file.impl.go`).
- New behaviour is added as new exported functions or optional config fields with
  zero value = old/default behaviour (e.g. `NewGormDbE` next to `NewGormDb`,
  `ListenE` next to `Listen`).
- Security-sensitive defaults: never log secrets or DSNs, build file paths with
  `upload.SafeJoin`, validate sort columns, fail closed on errors.
- Run `gofmt` before committing.

## Errors and HTTP

- Domain code returns `*errs.Error` (Kind, stable `Code`, safe `Message`, `Fields`, wrapped cause).
  `pgerr.Translate` maps `pgconn.PgError` SQLSTATEs (23505/23503/23502/23514/22xxx/40001/40P01/08xxx)
  and gorm sentinels onto it; never match on error text.
- `httpx` renders everything as RFC 9457 `application/problem+json` with `code`,
  `correlation_id` (= `X-Request-ID`) and `errors[]` for validation. `httpx.Configure(&cfg)` +
  `api.UseMiddleware(httpx.Correlate())` wire an API; `server.CreateFiber`/`Create` already do.
- 5xx never echoes cause text: the generic layer (`dbFail`) and `httpx.NewError` log the cause with the
  correlation id and return a generic detail. New code must keep that rule.
- Generic CRUD status codes: create 201 (+`Location` via `handler.SetupAuthCrudRoutes`/`dtos.WithLocation`),
  get/update/delete/count 200, no row on update/delete 404, unique/FK 409, bad input 400, validation 422.
- Auth middleware: 401 + `WWW-Authenticate: Bearer` (invalid/expired/revoked/missing token), 403 (not
  permitted), 503 + `Retry-After` when the revocation store or role resolver fails (fail closed).
  Codes: `auth.unauthenticated`, `auth.forbidden`, `auth.token_revoked`.
- SQL identifiers that come from config or clients (`Opt.AuthKey`, cursor order column, sort column) are
  validated as plain identifiers and fail closed.
- PATCH: `generic.PatchController` + `httpx.Omittable[T]` (absent = untouched, null = clear, value = write).

## Versioning policy

The module is published as v1.x but the API is **not stable**.

- Patch releases (v1.1.x) are non-breaking: no removed/renamed exported identifiers,
  no signature changes. Behaviour changes only for security fixes.
- Breaking changes go to minor bumps (v1.2, v1.3, ...) and are listed in
  `changelog.md` under a `BREAKING` heading, together with a "Migrating from" guide
  (status codes, body shapes, removed identifiers, how to adopt new APIs). v1.2.0 is the first such release.
- Every release gets a `changelog.md` section.

Tagging (a human does this):

```sh
git tag -a vX.Y.Z -m "Release vX.Y.Z"
git push origin vX.Y.Z
```

## Testing

```sh
export PATH=$PATH:/usr/local/go/bin
go build ./... && go vet ./... && test -z "$(gofmt -l src)" && go test ./...
```

Tests must not need Docker or external services (use sqlite in memory, httptest).

## Agent work reports

Any AI agent (Claude or other) that changes this repo writes a report of what it
did before ending its session:

- Path: `_docs/report/claude/report-{MM-DD}.md`, using the current date, e.g. `report-12-10.md`.
- If that file already exists, add a number: `report-12-10-2.md`, `report-12-10-3.md`, ...
  Never overwrite an earlier report.
- Content: branch and commits, what changed and why, what was verified (tests run and
  result), what is unfinished, and follow-ups for a human.
