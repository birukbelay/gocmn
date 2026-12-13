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

## 1.2.0

**BREAKING release.** The API is not stable; breaking changes ship in minor versions. Read
"Migrating from 1.1.x" below before upgrading.

### BREAKING

- **Status codes (generic CRUD).** Update and delete now answer **200** (they answered 201);
  `DbUpdateMany` and `DbDeleteMany` answer 200. An update or delete that matches no row answers
  **404** with code `not_found` (it answered 417 `StatusExpectationFailed`). Create still answers 201
  and now sends a `Location` header when routed through `handler.SetupAuthCrudRoutes` (or
  `dtos.WithLocation`).
- **Error body shape.** Every error is `application/problem+json` (RFC 9457):
  `{type,title,status,detail,instance,code,correlation_id,errors[]}`. It replaces huma's default
  `{title,status,detail,errors}` and the `GResp` error envelope on failure.
  Validation failures (huma's 422) list problems in `errors[]` (`field`, `location`, `message`).
- **5xx no longer leaks.** Database/driver error text is never in a response. `DbX` functions return
  a generic message (`GResp.Error`) and a classified error; the cause is logged with the correlation id.
  Unique violations answer 409 `conflict`, foreign key 409 `foreign_key_violation`, not-null/check/too-long
  400, serialization/deadlock 503 `retryable` with `Retry-After`.
- **Auth middleware.** Missing/invalid/expired/revoked token: **401** with `WWW-Authenticate: Bearer`
  (`error="invalid_token"` when a token was presented; it was 403 "Token Not Valid" plain text).
  Authenticated but not permitted: **403** (it was 401). Codes: `auth.unauthenticated`,
  `auth.forbidden`, `auth.token_revoked`. The `Authorization` header must use the `Bearer` scheme.
  A revocation store or permission resolver failure still fails closed but answers **503**
  `unavailable` with `Retry-After` (it answered 401).
- **`AuthKey` must be a plain identifier** (`org_id` or `table.org_id`). Anything else fails the query
  closed with `generic.ErrAuthKeyInvalid`. Cursor order columns are validated the same way (400 `invalid_cursor`).
- **Invalid `start_date`/`end_date` and cursors** answer 400 (they answered 500).
- **`dtos.HumaResponse` has a new `Location` header field** (empty is not sent).
- **Removed:** `dtos.NotModifiedErr`, `dtos.NotModifiedErrPtr`, `dtos.GHumaReturn`,
  `(*server.FiberServer).SetupMiddleware`, `(*smtp.SmtpSender).SendVerificationCodeEmbeded`
  (`SendEmailTmpl` stays, moved to `tmpl-sender.go`), the commented-out `UpdateMany` controller, and the
  dead commented block in `AuthorizeOrg`. `AuthorizeOrg` now answers 403 (was 401) for an insufficient org role.

### Added

- `src/errs`: `errs.Error` (Kind, stable Code, safe Message, Fields, wrapped Err, RetryAfter) with
  `Invalid/NotFound/Conflict/Forbidden/Unauthenticated/Precondition/RateLimited/Unavailable/Internal`,
  `From`, `KindOf`, `CodeOf`.
- `src/pgerr`: `Code`, `IsUniqueViolation`, `IsForeignKeyViolation`, `IsCheckViolation`, `IsRetryable`,
  `IsNoRows`, `EscapeLike` and `Translate(err) *errs.Error`, all on `pgconn.PgError` SQLSTATE codes
  (no string matching). `pgx/v5` is now a direct dependency.
- `src/httpx`: `Problem`, `FieldError`, `NewProblem`, `NewError`, `FromErr`, `Err`, `StatusFor`,
  `WriteProblem`/`WriteErr` (for middleware), `InstallHooks` (sync.Once), `Configure(*huma.Config)`,
  `Correlate()` (X-Request-ID; reuses the id the 1.1.47 server middleware already set), `CorrelationID`,
  `WithCorrelationID`, `Omittable[T]`, `PatchColumns`, `ErrEmptyPatch`, `List`/`NewList`, `LinkHeader`
  (RFC 8288 first/prev/next/last), `WeakETag`, `CheckIfMatch` (412), `CheckIfNoneMatch` (304),
  `Location`, `RetryAfter`, and the `Code*` constants.
- `generic.PatchController` / `NewPatchController`: PATCH that writes only sent fields; explicit null clears;
  an empty body is 400 `empty_patch`.
- `dtos.WithLocation`; `generic.ErrAuthKeyInvalid`.
- Servers: `server.CreateFiber` and `server.Create` call `httpx.Configure` and `Correlate`; fiber's
  `ErrorHandler` renders 404, 405 (with `Allow`), 413 as problems. gin keeps gin's own 404/405.

### Migrating from 1.1.x

1. **Status codes.** Clients that checked for 201 after update/delete must accept 200. Clients that
   treated 417 as "nothing changed" must treat 404 as "no such row".
2. **Error parsing.** Read `status`, `code` (stable, branch on this), `detail` (human) and `errors[]`.
   Do not parse `detail` text. Quote `correlation_id` when reporting a failure. The `X-Request-ID`
   response header carries the same value.
3. **Auth.** On 401 refresh or re-login; on 403 do not retry. Send `Authorization: Bearer <jwt>`.
   A 503 from auth is transient, retry after `Retry-After`.
4. **Your own server.** If you do not use `server.CreateFiber`/`server.Create`, add:
   ```go
   cfg := huma.DefaultConfig("API", "1.0.0")
   httpx.Configure(&cfg)
   api := humafiber.New(app, cfg)
   api.UseMiddleware(httpx.Correlate())
   ```
   Without `Configure`, handler errors from the generic layer are still problems, but huma's own
   validation errors keep huma's default shape.
5. **Your handlers.** Return `httpx.Err(ctx, err)` or an `*errs.Error`; wrap Postgres errors with
   `pgerr.Translate`. Do not put `err.Error()` into a response.
6. **AuthKey.** Check every `Opt.AuthKey` / controller `AuthKey` is a plain column name.
7. **Removed identifiers.** Replace `dtos.NotModifiedErr` with `dtos.NotFoundErrS`, `dtos.GHumaReturn(&r, err)`
   with `dtos.HumaReturnG(r, err)`. Drop calls to `FiberServer.SetupMiddleware` (it did nothing).
8. **PATCH.** Use `generic.NewPatchController` with an update DTO of `httpx.Omittable[T]` fields:
   ```go
   type WidgetPatch struct {
       Name httpx.Omittable[string] `json:"name"`
       Note httpx.Omittable[string] `json:"note"` // null clears (pointer column -> NULL)
   }
   ```
   Fields match model fields by Go name.
9. **Lists and caching (optional).** `httpx.NewList` plus `httpx.LinkHeader(requestURL, total, limit, offset)`
   for the `Link` header; `httpx.WeakETag(updatedAt, version)` with `CheckIfMatch`/`CheckIfNoneMatch`
   for 412/304. The existing `dtos.PResp` envelope is unchanged.


## 1.3.0

RFC 7396 merge patch, RFC 9110 conditional PATCH (strong ETags, `If-Match`, `If-None-Match`), RFC 9457
problem type URIs, and pointer metadata fields in `GResp`/`PResp`. The larger redesign that follows is
planned in `_docs/design/v1/`.

### BREAKING

- **`generic.PatchController` speaks conditional requests.** `UpdateOneById` now takes
  `*dtos.HumaReqBodyIdIfMatch[U]` (was `*dtos.HumaReqBodyId[U]`) and `GetOneById` is overridden with
  `*dtos.HumaInputIdConditional`. Handlers registered with `huma.Register(api, op, c.UpdateOneById)` keep
  compiling; code that calls them directly or wraps them with a fixed input type must switch to the new types.
  Both add optional headers (`If-Match`, `If-None-Match`) to the OpenAPI document.
- **`httpx.CheckIfMatch` uses strong comparison** (RFC 9110 section 13.1.1): a weak tag (`W/"..."`) never
  matches, and `"*"` needs an existing representation. Issue tags for If-Match with the new `StrongETag`.
- **`dtos.GResp` / `PResp` metadata fields are pointers.** `RowsAffected` and `Count` are `*int64`, `HasMore`,
  `HasPrev` and `GResp.Ok` are `*bool`, all `omitempty`. nil (not set) is left out of the JSON; a set `0` or
  `false` is still sent, so a real "count": 0 or "has_more": false never disappears. The `dtos` constructors
  (`ReturnOffsetPaginatedS`, `ReturnCursorPaginatedS`, `SuccessOkCode`, `SuccessCreated`, ...) keep their
  value parameters and set the pointers. Code that builds or reads these fields directly must use pointers:
  `dtos.Ptr(total)` (new helper) to set, a nil check to read. The OpenAPI schemas mark the fields optional.
  `CursorStruct` (internal) keeps plain values. `body` is unchanged (an empty list is still `[]`).
- **`dtos.HumaResponse` has an `ETag` header field** (empty is not sent). Every operation's OpenAPI response
  now documents an optional `ETag` header: regenerate committed OpenAPI documents.

### Added

- `httpx.Configure` accepts `application/merge-patch+json` (RFC 7396) request bodies, decoded as JSON, and
  documents that media type on every PATCH operation next to `application/json` (`httpx.MergePatchContentType`).
  It no longer shares (or mutates) `huma.DefaultFormats`. Unknown media types still answer 415.
- `httpx.SetProblemTypeBase(base)` / `httpx.ProblemType(code)`: problem `type` becomes `base + code`
  (RFC 9457 section 3.1.1) instead of `about:blank`. Default unchanged.
- `httpx.StrongETag(updatedAt, version)` and `httpx.ParseETag(tag)` (reads strong and weak tags back).
- `generic.PatchController`: strong `ETag` from the model's `UpdatedAt` on GET and PATCH; `If-None-Match`
  answers 304; `If-Match` (one tag or a list) is part of the UPDATE's `WHERE`, so a stale tag answers 412
  without a race, a missing row still 404, `"*"` behaves like no precondition.
- `dtos.HumaInputIdConditional`, `dtos.HumaReqBodyIdIfMatch[T]`.

### Migrating from 1.2.0

1. Regenerate OpenAPI documents (new optional headers and the merge-patch media type on PATCH).
2. If you wrap `PatchController.UpdateOneById` / `GetOneById` with your own function types, change their
   input type to `dtos.HumaReqBodyIdIfMatch[U]` / `dtos.HumaInputIdConditional` (generic wrappers over the
   input type need no change).
3. Optional: `httpx.SetProblemTypeBase("https://<your-docs>/problems/")` at startup.
4. If you call `httpx.CheckIfMatch` with tags from `WeakETag`, switch those to `StrongETag`.
5. `GResp`/`PResp` literals: `Count: total` becomes `Count: dtos.Ptr(total)` (same for `RowsAffected`,
   `HasMore`, `HasPrev`, `Ok`); reads of `resp.Count` become `if resp.Count != nil { ... *resp.Count }`.
