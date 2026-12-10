# Report 12-10: gocmn v1.1.47 hardening

Branch: release/v1.1.47 (not pushed, not tagged).

## Commits
- c102c56 docs: ARCHITECTURE.md and 1.1.47 changelog
- 72b1368 feat(ratelimit): opt-in fixed-window rate limiter with 429, Retry-After and RateLimit headers
- b199dc8 fix(email): sanitize SMTP headers, RFC 2047 subjects, dial timeout
- 3e685ba fix(server): timeouts, body limit, security headers, request id, safe CORS, ListenE, fail-closed revocation
- 963167a fix(generic): clamp pagination, validate sort, fail closed on partial tenant scope
- 6244c52 fix(upload): contain disk paths, sniffed content-type allowlist, bounded reads
- 0d4f4d5 style: gofmt src
- 6221487 fix(db): never log DSN, add pool settings, ping, UTC clock, safe DSN, NewGormDbE
- 068513d fix(crypto): bcrypt default cost and crypto/rand for random strings
- (this report, committed last)

## What changed and why
See changelog.md section 1.1.47. Fixes: bcrypt cost and crypto/rand; DSN no longer logged, pool
settings, ping, safe Postgres DSN, NewGormDbE; upload path containment and sniffed allowlist;
pagination clamp and sort validation; fail-closed tenant scope (applyAuthScope); fiber/gin hardening,
ListenE; SMTP header sanitizing and dial timeout; fail-closed revocation; new opt-in ratelimit package.
Also a separate gofmt commit (src was not gofmt clean before).

## Verification
go build, go vet, gofmt -l src (empty), go test ./... all pass; no Docker or external service needed.
Exported API compared with 068513d^ via go doc -all: nothing removed or renamed, only additions.

## Behaviour changes to know
- Uploads sniffed as HTML, SVG, XML or JavaScript are rejected; opt in with upload.AllowContentTypes. Other types stay allowed (StrictContentTypes switches to an allowlist). Changed by the orchestrator after review: blocking octet-stream etc. was too breaking for a patch release.
- GetPagiValues caps limit at 100; unknown or unsafe sort columns fall back to created_at.
- /version no longer returns origins. Fiber CORS drops credentials when origins contain "*".
- Revocation store errors now reject the request (status 401, unchanged codes; v1.2 for code changes).
- GetFileInfo now rewinds the file after sniffing (previously disk uploads could lose the first 512 bytes).

## Unfinished / follow-ups
- Rate limiter has an in-memory store only; the existing KeyValServ has no atomic increment, so a Redis
  Store (INCR + EXPIRE) is a follow-up.
- Cloudinary/S3/Firebase providers were not path-audited beyond the shared validation.
- AuthKey is interpolated into SQL (developer-supplied); consider validating it as an identifier in v1.2.
- Status codes 401 vs 403 in auth middleware left for v1.2.
