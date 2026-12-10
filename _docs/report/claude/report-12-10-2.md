# Report 12-10-2: gocmn v1.2.0 (breaking release)

Branch: release/v1.2.0 (not pushed, not tagged). Builds on v1.1.47 (report-12-10.md).

## Commits
- 37ac9b7 feat(errs,pgerr): typed errors, SQLSTATE translation
- df7beaf feat(httpx): problem+json, correlation, Omittable, Link/ETag helpers
- 3bcb680 feat(generic,dtos,server)!: CRUD status codes, problem errors, PATCH controller, removals
- 1889bc1 feat(middleware)!: 401/403/503 with Bearer challenge and problem codes
- 27a5a6f fix(generic): validate cursor order column
- docs commit (changelog 1.2.0, ARCHITECTURE) and this report

## What changed and why
Ported the ksa-api error/HTTP model without ksa dependencies (errs, pgerr, httpx), then used it
in the generic layer, servers and auth middleware. Full list and migration guide: changelog.md 1.2.0.
Design choices:
- Problem is global once `httpx.Configure`/`InstallHooks` runs (ksa made it per-operation); a huma
  transformer stamps correlation_id and instance, so dtos can build errors without a ctx.
- 5xx leak fix is at the source: `generic.dbFail` classifies, logs with correlation id, returns a
  generic message; `httpx.NewError` also drops cause text for 5xx.
- Location is added by the CRUD route wrapper (`SetupAuthCrudRoutes`) since controllers do not know their path.
- PatchController lives in `generic` (not httpx) to avoid an httpx -> generic import cycle.

## Verified
`go build ./... && go vet ./... && gofmt -l src && go test -count=1 ./...` all pass, no Docker
(sqlite memory, httptest, fiber app.Test, humatest). New tests: errs, pgerr (constructed PgError),
httpx (problem shapes, no leak, correlation, Link, ETag, Location, Omittable/PatchColumns),
generic (statuses, 404, 409, 5xx no leak, AuthKey, cursor, PatchController), generic/handler
(fiber end to end incl. Location, 404/405 problems), middleware (401/403/503, revoked, org).

## Findings
- AuthorizeOrg: no bypass found. The "stray empty block" was a commented-out block; the claims
  checks run before the empty-roles shortcut. Cleaned and switched to 403.
- Found and fixed: cursor order column from the client was interpolated into SQL (now validated).
- DbDeleteByFilter returned 404 for any DB error; now classified.

## Unfinished / follow-ups
- `Link` header is not wired into the generic offset list (needs the request URL in the controller
  input); helpers exist. dtos.PResp envelope unchanged.
- gin server keeps gin's plain 404/405 (no problem handler); GIN has no request-id middleware, Correlate mints one.
- huma validation stays 422 (not remapped to 400).
- ksa's per-operation `RegisterProblem`, multipart/upload and stream helpers were not ported.
- `go mod tidy` moved fiber/v2 to indirect and added otel/trace and pgx/v5 as direct.
- A human should tag v1.2.0 after review, and consumers need the migration guide.
