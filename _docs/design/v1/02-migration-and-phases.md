# gocmn redesign (v2): bugs first, phases, consumer migration

## 1. Fix first, on the 1.3.x line (security and correctness)

These do not need the redesign and should ship as 1.3.1, so ksa, harmony and goapi2 get them without
migrating. Each needs a regression test. File references are to gocmn 1.2.0 and need checking before
editing.

| # | Problem | Where | Fix |
| --- | --- | --- | --- |
| 1 | Cursor is unsigned base64 `col\|val\|id\|fwd`. The client's column overrides the server sort and bypasses `AllowedSort`, so any column can be probed by comparison. A `\|` in a value breaks parsing. | `generic/query-helpers-cursor.go`, `util/cursor_pagination.go` | Ignore the column in the cursor (use the query's validated sort); reject cursors whose column differs. Signing comes with the redesign. |
| 2 | Cursor generation panics on a nil pointer field (null `*time.Time`) and logs every sort value | `util/cursor_pagination.go` | Handle nil; remove the log line. |
| 3 | Cursor mode skips search, `In`/`NotIn`, dates and tags. `searchTags` result is discarded. `Count` runs after the cursor `WHERE`, so it shrinks each page. | `generic/query-db.go` (`DbFetchManyWithCursor`) | Apply the same filters as offset mode; count before the cursor condition. |
| 4 | Unvalidated identifiers reach SQL: `Opt.InQueries`/`NotInQueries` keys, `PrefixColLike`, `TxtSearchCols`, `pagi.Select` | `generic/query-helpers.go` | Validate with the existing identifier check; fail closed. |
| 5 | `PatchController` ignores tenant scope (calls the update with an empty `Opt`) | `generic/generic-controller-patch.go` | Accept an `Opt` provider (auth key and value from context) like the auth controllers. |
| 6 | `AuthGetOneById` hard-codes `Debug: true`, so SQL with values is logged in production | `generic/generic-controller-v2-auth.go` | Remove. |
| 7 | JWT accepts any HMAC algorithm; no `iss`/`aud`; secrets of any length | `crypto/jwt.go` | `WithValidMethods(HS256)`, minimum key length. (`crypto` is removed in the redesign; goauth owns auth.) |
| 8 | Email senders discard the `embed.FS` they are given and then panic on `fs.Open` | `provider/email/fs.sender.go` | Store the FS; return errors instead of panicking. |
| 9 | Disk upload overwrites on name collision (15-char slug names, `os.Create`) | `provider/upload/diskUpload` | Random suffix plus `O_EXCL`. |
| 10 | `LocalFileConfig` has two fields with koanf key `FILE_SERVE_URL` | `config/config.structs.go` | Rename one. |
| 11 | `LinkHeader` emits `limit`/`offset`, but `PaginationInput` reads `_limit`/`_page` | `httpx/list.go` | Emit the names the API reads. |
| 12 | `Base.BeforeUpdate` sets local `time.Now()` while GORM's `NowFunc` is UTC | `base/common.go` | Use UTC. |
| 13 | `errs.KindPrecondition` maps to 422 while HTTP preconditions are 412 | `httpx/problem.go` | Document it in 1.3.1; the redesign's split into `FailedPrecondition` (422) and `PreconditionFailed` (412) fixes it. |
| 14 | `fmt.Errorf("invalid token: %w", err)` with a nil `err` in `Authorize` | `server/middleware` | Return a fixed error. |
| 15 | `NewGormDb`, config loaders and `Listen` call `log.Fatal` or panic | several | Keep for 1.3.x (behaviour), make sure the `...E` variants exist and are documented; removed in the redesign. |

Done on branch `feat/conditional-mergepatch-problem-types` (unreleased, breaking):
- RFC 7396 merge patch.
- Strong ETags with race-free `If-Match` and `If-None-Match` on `PatchController`.
- Strong comparison in `CheckIfMatch`, as RFC 9110 requires.
- Problem type URIs.

It shipped as v1.3.0 and is rebased onto the redesign's `crud.Controller` later.

## 2. Phases

Each phase ends green:
- `go build`, `go vet` and `gofmt` clean.
- `go test ./...` passes in every module, with no Docker except `testkit`.
- goapi2 builds and passes its full suite against the branch through an untracked `go.work`.

Every phase gets a changelog section with BREAKING and "Migrating from" notes.

### Phase 0: decide and prepare (no code)

- Decide D1 (`/v2` module path or v1.4), D3 (envelope shape) and the integration module list (D2).
- Ship 1.3.1 with section 1.
- Freeze 1.3 except for security fixes. New features go to the redesign branch only.

### Phase 1: repository layout and core errors

- Create the module skeleton (`go.mod` per integration module, `go.work` for development, CI per module).
- Move `errs`, `pgerr` and `httpx` up (no `/src/`); split `problem` out of `httpx`.
- Make the goauth hook composition work in both orders (test with both).
- Add `model`, `enum`, `config` (ksa's loader), `logx`.
- Delete `resp_const`, `consts`, `base`, `logger`, `crypto`, `server/middleware`, gin.
- Gate: core module's `go.mod` lists no cloud SDK, web framework or non-Postgres driver.

### Phase 2: data access

- `page` (offset plus signed keyset cursors, `Link` with the API's own query names), `repo` (schema-resolved
  identifiers, scopes on reads and writes, `Tx`), `scope`.
- Port every test of `generic` and add coverage that is missing today:
  - offset and cursor paging, including NULL sort values;
  - cursor tampering;
  - filters in both modes;
  - scope on PATCH and DELETE;
  - upsert;
  - associations.
- Gate: a fuzz test on cursor decoding; no exported function takes a raw SQL fragment as a `string`.

### Phase 3: HTTP layer

- `crud` (Controller, `Item`/`List`, `Register`, decorators), `ops` (registry and `Authorizer`), `health`,
  `app.Run`, `ratelimit` with a store interface.
- `fiberx` module (Fiber v3 bootstrap: timeouts, body limit, security headers, recover as a problem,
  correlation, docs route).
- Gate:
  - humatest suites for status codes (201 + `Location`, 200, 204, 404, 409, 412, 428 opt-in, 304, 415, 422);
  - merge patch;
  - `Link`/`X-Total-Count`;
  - 401 vs 403 with `WWW-Authenticate`;
  - the OpenAPI document has no `Authorization` header parameters.

### Phase 4: cross-cutting packages

- `media`, `audit` (with hash chain), `outbox`, `idempotency`.
- Integration modules: `storage/{disk,s3,gcs,cloudinary}` (S3 on AWS SDK v2), `mail/smtp`, `push/fcm`,
  `kv/redis` (KV, idempotency store, rate-limit store), `realtime/socketio`, `telemetry`.
- Gate: each integration module has unit tests with fakes; the S3/GCS/Cloudinary ones are behind a build tag
  for live runs.

### Phase 5: tooling and docs

- `archtest`, `openapitest`, `atlasx`, `testkit`.
- Rewrite `ARCHITECTURE.md`, `readme.md` (one example per package), and the migration guide.
- Gate: goapi2's own `src/arch`, `cmd/openapi` and `migrations/loader` replaced by calls into these packages
  with no behaviour change.

### Phase 6: release

- Tag the core and each integration module.
- goapi2 moves first (it is the template), then ksa, then harmony (section 3).

## 3. Consumer migration

### goapi2 (template; moves first, smallest)

- Small surface: 15 `dtos` imports, `PatchController` in category, media hooks, `CreateFiber`.
- Steps:
  1. Bump gocmn.
  2. Replace `platform/model` with `gocmn/model`, `platform/ops` with `gocmn/ops`, and `modules/media`
     internals with `gocmn/media`. The module keeps its routes.
  3. Use `crud.Register` in category.
  4. Swap `src/arch` and `cmd/openapi` internals for `archtest` and `openapitest`, and `pgshared` for
     `testkit`.
  5. Regenerate `api/openapi.json`.
- The generator (`scripts/newproject`) needs no change beyond paths.

### ksa-api (1.1.44)

- **Delete** `platform/{errs,pgerr}` and most of `platform/httpx`. They are the origin of gocmn's versions.
- Keep the project-specific parts or move them into gocmn packages:
  - `ReadUploads`/CSV streaming become `httpx` additions if a second consumer needs them.
  - `Actor`/`IsAdmin` stay in ksa; they depend on goauth claims.
- Replace `httpx.Controller` (52 uses) with `crud.Controller`. `AuditedCRUD` becomes `audit.Record`, and
  `media` hooks become `media.Track`.
- Mind the two `InstallHooks` and two `Correlate` problem. ksa currently installs its own after goauth's;
  phase 1's hook composition must cover that order.
- Tests that read `resp.Body.Body.X` keep working with D3 (the `body` key stays). Tests that read
  `Status`/`Count` from the body move to headers and `page`.
- Upgrade path: with a `/v2` module path, move package by package. With v1.4, first move to 1.3.x
  (404/200 status changes, conditional PATCH), then to 1.4.

### harmony-api (1.1.29, Fiber v2)

- Largest surface:
  - 659 `GResp`, 218 `HumaInputId`, 156 `HumaReturnG`;
  - about 300 direct `Db*` calls;
  - 755 `huma.NewError(..., err.Error())` calls, which leak error text.
- Blocking today: `provider/db/sql` was renamed to `gorm_db` in 1.2. The error body shape changes. The 1.2
  status codes (update and delete 200, missing row 404) already pass harmony's CRUD contract test.
- Plan:
  1. Upgrade to 1.3.x first. Rename `sql_db` to `gorm_db`, adopt `httpx.Configure`, and drop harmony's
     `platform/{errs,httpx,pgerr}` copies.
  2. Codemod `huma.NewError(500, "Failed to X: "+err.Error())` to `return errs.Internal("x.failed", "...").Wrap(err)`.
     It is mechanical, removes the 281 places that leak `err.Error()`, and is worth doing on its own.
  3. With `/v2`, migrate module by module from `Db*` to `repo.Repo[T]`, one module per PR. The v3 refactor
     plan in harmony's `_docs/design/v3` already splits it into modules.
  4. Fiber v2 stays. harmony uses core at the huma level; `fiberx` is optional.
- harmony's payments library can then depend on gocmn core: it has no Fiber, cloud SDK or `dtos`
  dependencies to fear.

## 4. Open questions for the human

1. D1: `/v2` module path (recommended) or v1.4 in place?
2. D3: keep the `body` envelope (recommended) or plain resources?
3. Integration modules: keep gcs/firebase/cloudinary at all? Only harmony uses cloudinary and firebase push.
4. Does anything outside these three repos import gocmn (the "hotel" project harmony's payments doc mentions)?
   If so, survey it before phase 1.
5. Should `testkit` pin testcontainers versions with goapi2's current setup (`postgres:16`, one shared pair)?
