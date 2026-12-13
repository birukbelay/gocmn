# Report 12-13: merge patch, strong ETags / If-Match, problem types; redesign plan

Branch `feat/conditional-mergepatch-problem-types` (from `main` 3fd2592). Nothing committed yet.

## What changed

- `httpx.Configure` accepts `application/merge-patch+json` (RFC 7396) and documents it on every PATCH;
  it copies the format map instead of mutating `huma.DefaultFormats`.
- `httpx.SetProblemTypeBase` / `ProblemType`: problem `type` = base + code (default stays `about:blank`).
- `httpx.StrongETag`, `httpx.ParseETag`; `CheckIfMatch` now uses strong comparison (RFC 9110 13.1.1).
- `generic.PatchController`: strong ETag from `UpdatedAt` on GET and PATCH, `If-None-Match` 304, `If-Match`
  (single or list) inside the UPDATE's WHERE (412 when stale, 404 when gone).
- `dtos.GResp`/`PResp`: `RowsAffected`/`Count` are `*int64`, `HasMore`/`HasPrev`/`Ok` are `*bool` (`omitempty`):
  nil is left out of the JSON, a set 0/false is sent. Constructors unchanged; new `dtos.Ptr`.
- `dtos.HumaResponse.ETag`, `dtos.HumaInputIdConditional`, `dtos.HumaReqBodyIdIfMatch`.
- `changelog.md`: "1.3.0" with BREAKING and migration notes.
- `_docs/design/v1/{00-overview,01-packages,02-migration-and-phases}.md`: the redesign plan (after 1.3.0), based on
  surveys of ksa-api, harmony-api and goapi2 and an audit of gocmn 1.2.0.

## Verified

- `go build ./...`, `go vet ./...`, gofmt clean, `go test ./...`: all packages ok.
- New tests: `TestPatchControllerConditional`, `TestMergePatchMediaType`, `TestProblemTypeBase`, the updated
  `TestConditional`.
- goapi2 (branch `refactor/modular-layout`) against this branch via an untracked `go.work`: build and the full suite (all e2e
  included) pass. Its OpenAPI drift test fails as expected (new
  `ETag`/`If-Match` headers and merge-patch media type) until goapi2 bumps gocmn and regenerates the spec.

## Not done / follow-ups

- Breaking for code that calls `PatchController.UpdateOneById` with `HumaReqBodyId` or wraps it with fixed
  input types; documented in the changelog.
- The 1.3.1 security list in `_docs/design/v1/02-migration-and-phases.md` section 1 is not started.
- Decisions D1 (module path), D3 (envelope) and the integration module list need a human.
