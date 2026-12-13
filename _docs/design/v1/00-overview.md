# gocmn redesign (v2): overview and decisions

Status: proposal (2026-12-13). Breaking by design. gocmn v1.3.0 (merge patch, conditional PATCH, problem
types, pointer metadata) is already released; this plan is the release after it. Files in this folder:

- `00-overview.md` (this file): what the consumers do with gocmn today, goals, the decisions, the target layout.
- `01-packages.md`: the design of each package (API sketches).
- `02-migration-and-phases.md`: bugs to fix first, the phases, and how each consumer moves over.

Inputs: read-only surveys of the three consumers (ksa-api on gocmn 1.1.44, harmony-api on 1.1.29 with
Fiber v2, goapi2 on 1.2.0), an audit of gocmn 1.2.0 itself, and the work already on branch
`feat/conditional-mergepatch-problem-types` (merge patch, strong ETags and `If-Match`, problem type URIs;
released as v1.3.0, see `changelog.md`). Counts below come from those surveys and are approximate.

## 1. What the consumers actually do

### 1.1 What they use

| | ksa-api | harmony-api | goapi2 |
| --- | --- | --- | --- |
| gocmn version / Fiber | 1.1.44 / v3 | 1.1.29 / v2 | 1.2.0 / v3 |
| `dtos` imports | 74 (`HumaResponse` 162, `GResp` 152, `PaginationInput` 137) | 179 (`GResp` 659, `HumaInputId` 218, `HumaReturnG` 156) | 15 |
| `generic` imports | 40, controllers via its own wrapper (52 uses) | 74, mostly `Db*` functions directly (`DbGetOneByID` 109) | 9, `PatchController` |
| Other | `config` structs, `gorm_db`, `redis`, `s3Upload`, `CreateFiber` | `consts.OperationId` (342), `logger`, `crypto`, `cloudinary`, `firebase` | `httpx`, `errs`, `pgerr`, `server`, `telemetry` |
| Never used | `server/middleware`, `generic/handler`, `crypto`, `base`, `util` | `server`, `middleware`, `ratelimit`, `base`, `generic/handler` | `crypto`, `base`, gin |

All three take authentication from `better-go-auth/goauth`, not from gocmn's `crypto`/`middleware`.

### 1.2 What all three rebuilt themselves

These are the strongest signals for what a common library should own:

| Pattern | ksa-api | harmony-api | goapi2 |
| --- | --- | --- | --- |
| Error taxonomy, problem+json, PATCH `Omittable`, SQLSTATE mapping | `platform/{errs,httpx,pgerr}` (the origin of gocmn 1.2) | `platform/{errs,httpx,pgerr}` (older fork) | uses gocmn 1.2 |
| Base model types (ULID `ID`, `IDSlug`, timestamps, `JsonB`, `Ptr`) | `platform/model` | `models/0_common.go` | `platform/model` |
| Media upload plus usage tracking and handler hooks | `platform/media` | `models/0_media.go`, `0_general/media` | `modules/media` |
| Audit log | hash-chained `audit` plus a CRUD decorator | `AuditLog` model, no writer | `AuditLogEntry` model |
| Operation id and access map per route | 369 `OperationMap` refs | `models/ops` (12 files) | `platform/ops` |
| Row scoping and ownership checks | `ScopedList`/`ScopedGet`, `RegisterCreatedByHook` | 31 copies of `verifyOwnership`, `orgflow` | `authctx` |
| Config loader | own koanf loader ("matches gocmn" but stricter) | gocmn `LoadConfigTParam` | gocmn |
| Tracing/logging | `platform/obs` (slog, traceparent, panic-safe goroutines) | `telemetry` (copy of gocmn's) | gocmn `telemetry` |
| Test infrastructure | testcontainers pg/redis, shared DB, seed helpers | 1.5k lines of helpers, CRUD contract test | `pgshared`, template DB clone, e2e harness |
| Repo guardrails | `src/arch` (layers, filenames, GORM pitfalls) | `src/arch` (adapted from ksa) | `src/arch` |
| OpenAPI drift test, Atlas loader | yes | yes | yes |
| Typed string enums with `Valid()` | `platform/enums` | yes | no |

Harmony also wrote its own payments library (`github.com/discoveret/payment`), which deliberately has
**no** gocmn dependency "because harmony and hotel pin different gocmn versions". That is the cost of
breaking changes inside v1: consumers freeze, fork, or avoid the library.

### 1.3 What is wrong in gocmn today

- **Too many ways to do one thing:**
  - Five controller families (`IGenericController`, `IGenericAuthController`, `IController` with a sixth type
    parameter, `PatchController`, `GormRepo`) share copy-pasted bodies.
  - Three response envelopes: `GResp`/`PResp`, `httpx.List`, `dtos.Resp`.
  - Three code vocabularies: `resp_const` upper-snake, `httpx.Code*`, free-form `errs.Code`.
  - Three logging stacks: zerolog, slog, ANSI-colour `logger`.
- **Library code that kills or hides:**
  - `log.Fatal` in `NewGormDb` and config loading; panics in `Listen`, email and random string generation.
  - `context.Background()` inside providers; `GResp` and `error` both carry a failure, and it is logged twice.
- **One module pulls everything:** about 46 direct requirements. AWS SDK v1 (end of life), Firebase/GCS,
  Cloudinary, gin and Fiber, socket.io, 13 OTel modules, and four GORM drivers including CGO SQLite all reach
  every consumer through minimal version selection.
- **Naming and paths:** `/src/` in every import path; packages `resp_const`, `gorm_db`, `pushNotification`,
  `s3Upload` (declared `package s3Client`); typos in exported names (`NewDidkUploader`, `NewOptonal`,
  `DbFetchWihtIn`).
- **Security and correctness bugs.** The full list is in `02-migration-and-phases.md` section 1. The worst:
  - Unsigned cursors that let a client choose any column to compare (an ordering oracle).
  - Cursor mode silently ignores filters.
  - `PatchController` is not tenant-scoped.
  - A hard-coded `Debug: true` logs SQL with values.
  - JWT accepts any HMAC algorithm.
  - Email senders discard their `embed.FS` and panic.
- **Standards drift:**
  - `errs.KindPrecondition` maps to 422 while HTTP preconditions are 412.
  - `LinkHeader` emits `limit`/`offset` while `PaginationInput` reads `_limit`/`_page`, so generated links
    cannot be followed.

## 2. Goals and non-goals

Goals:

1. **One way per pattern.** One repository, one controller, one response model, one error vocabulary,
   one logger (`log/slog`), one config loader.
2. **Standards first.**
   - RFC 9457 problems; RFC 9110 semantics (status codes, conditional requests, `Retry-After`,
     `WWW-Authenticate`); RFC 8288 `Link`; RFC 7396 merge patch.
   - W3C Trace Context and OpenTelemetry; `log/slog`.
   - The IETF `Idempotency-Key` draft.
3. **Usable across projects without dragging their dependencies.** A small core module and opt-in
   integration modules; a consumer on Fiber v2 or without AWS pays nothing for them.
4. **Own what every project rebuilds:** base models, media and usage, audit, operation access maps,
   scoping, idempotency, outbox, test kit, repo guardrails, OpenAPI drift test, Atlas loader.
5. **Safe by default:**
   - No fatal or panic in library code.
   - Context first everywhere.
   - SQL identifiers validated.
   - Cursors signed.
   - Secrets never logged.
6. **Testable without Docker** for core, with a `testkit` for consumers that do use Docker.

Non-goals:

- Authentication and sessions. goauth owns them. gocmn keeps only a small `Authorizer` port that goauth
  (or anything else) implements.
- Business domains: payments, availability, translation, LMS.
- An ORM abstraction. GORM and Postgres stay the supported pair; SQLite is for tests only.
- Supporting gin. No consumer uses it.

## 3. Decisions

Each decision has a recommendation; the ones marked **(human)** need your call before phase 1.

### D1. Version and module path (human)

Recommendation: publish the redesign as **`github.com/birukbelay/gocmn/v2`** (tag `v2.0.0`), not `v1.4.0`.

- The import paths change anyway (dropping `/src/`, renaming packages), so every consumer edits imports
  either way.
- With a `/v2` path, v1 and v2 can be imported **in the same binary**. harmony (659 `GResp` uses) can move
  package by package instead of in one big-bang PR, and `go get -u` never pulls a breaking release into a v1
  consumer by surprise.
- The v1 line stays alive for security fixes (1.3.x), which also covers ksa (1.1.44) and harmony (1.1.29)
  until they migrate.

If you keep it in v1 (**v1.4**): same design, module path unchanged, but each consumer must migrate in one
step and must pin `v1.3.x` until then. Everything else in this plan applies unchanged.

### D2. A multi-module repository

The core module holds only the standard library, huma, GORM, pgx (for `pgconn.PgError`), the ULID library
and the OTel *API* (not the SDK). Integrations become their own modules in the same repo, tagged
`<dir>/vX.Y.Z`:

```text
gocmn/                      core module: errs, problem, httpx, model, ops, repo, crud, page, config, logx, health, ...
gocmn/fiberx/               Fiber v3 server bootstrap, rate-limit adapter
gocmn/telemetry/            OTel SDK, exporters, slog bridge
gocmn/storage/s3/           AWS SDK v2
gocmn/storage/gcs/          Google Cloud Storage
gocmn/storage/cloudinary/
gocmn/storage/disk/         (could stay in core: stdlib only)
gocmn/mail/smtp/
gocmn/push/fcm/             Firebase Cloud Messaging
gocmn/kv/redis/             go-redis: KV store, idempotency store, rate-limit store
gocmn/realtime/socketio/
gocmn/testkit/              testcontainers (postgres, redis), template DBs, humatest helpers
```

Core defines the interfaces (`storage.Store`, `mail.Sender`, `push.Sender`, `kv.Store`); integration
modules implement them. A project imports `gocmn` plus the two or three integrations it uses.

### D3. Response model (human, recommendation below)

The RFCs allow envelopes, and every consumer and its frontend reads `.body` today. So keep **one** envelope,
slim and typed, and keep the key `body`:

```json
{ "body": { ...resource... } }
{ "body": [ ... ], "page": { "total": 120, "limit": 25, "offset": 50, "next_cursor": "..." } }
```

- The noise fields go: `status`, `code`, `message`, `error`, `ok`, `rows_affected`, `has_prev` and the
  zero-value `count`. Errors are only problems, never an envelope with `error` set.
- Lists also send `Link` (RFC 8288) built with the **same** query names the API reads (`_limit`, `_page`,
  `_cursor`), plus `X-Total-Count`.
- DELETE answers 204. RFC 9110 allows 200 with a body too, but nothing useful is in it today.
- Alternative: plain resources with no envelope, lists as arrays plus headers. Cleaner, but it breaks every
  frontend's `.body` reads for no standards gain. Not recommended.

### D4. One error vocabulary

- `errs.Error` (`Kind`, `Code`, `Message`, `Fields`, `RetryAfter`, cause) is the only domain error.
  `resp_const` and its sentinels are deleted; their messages become `errs` constructors.
- Codes are lower-snake with dotted namespaces (`not_found`, `auth.forbidden`, `media.too_large`).
  `problem.Type` is `base + code` when `SetProblemTypeBase` is set (done on the branch).
- Kind to status mapping:

  | Kind | Status |
  | --- | --- |
  | `Invalid` | 400 |
  | `Unauthenticated` | 401 |
  | `Forbidden` | 403 |
  | `NotFound` | 404 |
  | `Conflict` | 409 |
  | `PreconditionFailed` | 412 (new, HTTP conditional requests only) |
  | `FailedPrecondition` | 422 (renamed from `Precondition`: a business state rule; ksa has 144 uses) |
  | `TooLarge` | 413 |
  | `RateLimited` | 429 |
  | `Unavailable` | 503 + `Retry-After` |
  | `Internal` | 500 |

- Library code never logs an error it also returns. The HTTP layer logs once, at the boundary, with the
  correlation id.

### D5. One repository, one controller, composable decorators

- `repo.Repo[T]`: context first (`Get(ctx, id)`, `List(ctx, q)`, `Create`, `Patch`, `Delete`, `Count`),
  typed queries (no `any` filters), a transaction helper, and scopes as values.
- `crud.Controller[T, Create, Patch, Query]` replaces the five families. It wraps a repo and exposes huma
  handlers plus a `Register(api, crud.Routes{...})` that also builds operation ids and access entries.
- Cross-cutting behaviour is a decorator over handler functions, so projects stop re-spelling huma
  signatures: `scope.Tenant`, `audit.Record`, `media.Track`, `idempotency.Require`.
- Tenant and ownership scoping is a first-class `repo.Scope` applied to **every** read and write, PATCH and
  DELETE included. That fixes the `PatchController` hole by design.

### D6. Pagination

- Offset (`_page`, `_limit`) and keyset (`_cursor`), both in one `page.Query` and one `page.Meta`.
- Cursors are opaque, URL-safe, HMAC-signed, and bound to the sort column, direction and a hash of the
  filters. A cursor from another query, or a forged one, is a 400.
- Sort is chosen from an allowlist declared on the query type, never from the cursor.
- Count is optional (`_count=false` for large tables) and never runs after the cursor `WHERE`.

### D7. One config loader

Adopt ksa's koanf loader as `config.Load[T](opts...) (T, error)`:

- Sources: dotenv, `.env.<ENV>`, then OS environment. Decoding is strict (`ErrorUnset`) with blank-aware merge
  and decode hooks for trimmed ints, durations, CSV and flexible booleans.
- After loading it calls a `Validate() error` method when `T` has one.
- `config.Redact(v)` prints a struct with fields tagged `secret:"true"` masked.
- Vendor config structs move to their integration module (S3 config lives in `storage/s3`).

### D8. Observability

- `log/slog` only.
  - `logx.Handler` wraps any slog handler and adds `correlation_id`, `trace_id` and `span_id` from the
    context.
  - No ANSI codes in library output; pretty console output is the app's choice of handler.
- Core depends on the OTel API only. `telemetry` (its own module) sets up the SDK and exporters and returns a
  shutdown function; it never calls `slog.SetDefault` by itself.
- HTTP server spans and RED metrics come from huma middleware in core, so they work with any adapter.
- `Correlate()` reuses the W3C trace id as the correlation id when a span is active; problems carry
  `correlation_id` as today.

### D9. HTTP server and lifecycle

- Everything HTTP lives at the huma level (`httpx.Configure`, middlewares), so it is framework-agnostic.
  Only `fiberx` knows Fiber.
- `fiberx` targets Fiber v3. harmony keeps its own Fiber v2 server and uses core only, or moves to v3.
- `health`: `/healthz` (liveness) and `/readyz` (readiness, with named checks such as db, redis and
  storage, each with a timeout). goapi2 already has this shape.
- `app.Run(ctx, components...)`: start, wait for signal or context, graceful shutdown in reverse order
  with a deadline, flush telemetry.

### D10. Access control without owning auth

- `ops`: `OperationID` type, a registry that rejects duplicates at startup, and access entries (roles,
  description).
- `ops.Authorizer` interface (`Authorize(ctx, op OperationID, roles []string) error`) with an adapter for
  goauth.
- All three consumers hand-roll this today (342, 369 and about 30 references).
- gocmn's own JWT, session and middleware packages are removed. Password hashing goes too: goauth owns it.

### D11. New common packages, from the patterns all three rebuilt

`model`, `enum`, `media`, `audit`, `outbox`, `idempotency`, `scope`, `testkit`, `archtest`, `openapitest`,
`atlasx`. Each is specified in `01-packages.md` with the consumer code it replaces.

### D12. Integrations return domain values

- Storage, mail and push return Go values and `*errs.Error`, never `dtos.GResp`. Today ksa's storage
  returns an HTTP envelope.
- Every method takes a context.
- S3 moves to AWS SDK v2.

## 4. Target layout (core module)

```text
github.com/birukbelay/gocmn[/v2]
├── errs/          domain errors (Kind, Code, Fields, RetryAfter, cause)
├── problem/       RFC 9457 Problem, type URIs, huma hooks   (split out of httpx)
├── httpx/         Configure, Correlate, conditional requests, Link, Location, merge patch, Omittable
├── pgerr/         SQLSTATE -> errs translation
├── model/         ID (ULID), Slug, Timestamps, SoftDelete, JSON[T], Ptr
├── enum/          typed string enums: Valid(), huma schema, GORM scan/value
├── page/          Query (offset/keyset), Meta, signed cursors, Link building
├── repo/          Repo[T], Scope, Tx, typed query options (GORM)
├── crud/          Controller[T,C,U,Q], Routes, response types (Item[T], List[T])
├── ops/           OperationID, registry, access entries, Authorizer port
├── scope/         tenant/owner scopes and the created-by hook
├── audit/         audit entries, optional hash chain, handler decorator
├── media/         media + usage tracking over storage.Store, handler decorators
├── outbox/        transactional outbox table + dispatcher interface
├── idempotency/   Idempotency-Key middleware + Store interface (memory impl in core)
├── ratelimit/     limiter + Store interface (memory impl in core), huma middleware
├── storage/       Store interface, upload validation (sniffing, SafeJoin), disk impl
├── mail/          Sender interface, templates
├── push/          Sender interface
├── kv/            Store interface
├── config/        Load[T], Validate, Redact
├── logx/          slog handler with correlation/trace ids
├── health/        liveness/readiness handlers and checks
├── app/           Run: lifecycle and graceful shutdown
├── archtest/      reusable guardrail checks for a consumer's src/arch tests
├── openapitest/   "committed spec matches" helper
└── atlasx/        Atlas external-schema loader helper (models + custom SQL, forbidden statements)
```

Removed from core: `resp_const`, `consts` (app constants), `base` (replaced by `model`), `crypto`,
`server/middleware`, `logger`, gin, `generic` (replaced by `repo` + `crud` + `page`), and `dtos`
(replaced by `crud` response types and `page`).

## 5. Principles every package follows

- Context is the first parameter of anything that does I/O. No `context.Background()` inside the library.
- Errors are returned. No `log.Fatal`, `panic` or `os.Exit` outside `main` packages and tests.
- No package-level mutable state, except the opt-in process-wide huma hooks (`problem.Install`), which are
  documented and idempotent.
- Small interfaces defined where they are used; constructors take an options struct and validate it.
- Every exported identifier is documented. Packages are named with one lower-case word.
- Core has no build-time dependency on a cloud SDK, web framework or database driver other than Postgres.
- Tests run with `go test ./...` and no Docker (SQLite in memory, httptest, humatest); `testkit` is the
  only module that starts containers.
