# gocmn redesign (v2): package design

API sketches, not final signatures. "Replaces" names the gocmn code that goes away; "From" names the
consumer code each package absorbs. Package paths are shown without the module prefix.

## errs

Replaces: `resp_const` (codes, message table, sentinels), `errs` (kept and extended).
From: ksa and harmony `platform/errs` (same design; gocmn's is the superset).

```go
type Kind uint8 // Invalid, Unauthenticated, Forbidden, NotFound, Conflict, PreconditionFailed,
                // FailedPrecondition, TooLarge, RateLimited, Unavailable, Internal

type Error struct {
    Kind       Kind
    Code       string            // stable, lower_snake, dotted namespace: "media.too_large"
    Message    string            // safe for clients
    Fields     map[string]string // per-field problems
    RetryAfter time.Duration
    cause      error
}
func New(k Kind, code, format string, args ...any) *Error
func Invalid(code, format string, args ...any) *Error // ... one per Kind
func (e *Error) Wrap(cause error) *Error
func (e *Error) WithField(name, msg string) *Error
func KindOf(err error) Kind; func CodeOf(err error) string; func From(err error) *Error
```

Rules:
- `Precondition` is renamed `FailedPrecondition` (422). The new `PreconditionFailed` (412) is reserved for
  HTTP conditional requests.
- No logging in this package.

## problem (split out of httpx)

Replaces: `httpx/problem.go`, `httpx/hooks.go`, `dtos` error helpers (`InternalErrMS`, `BadReqM`, ...).

```go
type Problem struct { Type, Title string; Status int; Detail, Instance, Code, CorrelationID string; Errors []FieldError }
func From(ctx context.Context, err error) *Problem          // errs.Error / pgerr / huma errors -> Problem
func SetTypeBase(base string)                               // done on the branch as httpx.SetProblemTypeBase
func Install(cfg *huma.Config)                              // huma.NewError hooks + transformer (idempotent)
func Write(ctx huma.Context, p *Problem)                    // for middlewares
```

Rules:
- 5xx detail is always generic; the cause is logged once with the correlation id.
- 304 responses carry no body.
- **Coexisting with goauth's error formatter.** goauth also wraps `huma.NewError`. `Install` composes with an
  existing hook by calling it for errors it does not own, instead of replacing it. A test registers both in
  either order and checks the result.

## httpx

Keeps: `Configure` (calls `problem.Install`, merge-patch format), `Correlate`, `Omittable`/`PatchColumns`,
conditional requests (`StrongETag`, `WeakETag`, `ParseETag`, `CheckIfMatch` strong, `CheckIfNoneMatch` weak),
`Location`.
Moves out: `List`/`LinkHeader` go to `page`.

Additions:
- `Omittable` supports nested objects for RFC 7396. Today it is flat; a nested merge is a map of `Omittable`
  values or a `json.RawMessage` merged with `jsonpatch.MergePatch` semantics.
- `RequireIfMatch(op)`: an operation option that answers 428 when `If-Match` is missing. Opt-in per route.
- `Correlate()` uses the W3C trace id when a span is active, otherwise `X-Request-ID`, otherwise a ULID.
  Only one request-id implementation (today `server/fiber.go` and `httpx/correlation.go` both have one).

## model

Replaces: `base` (`Base`, `Ptr`, app models `Notice`/`LogTrace`/`Upload`/`Tag*`), `util.Ptr`.
From: `platform/model` in ksa and goapi2, `models/0_common.go` in harmony (three copies of the same types).

```go
type ID struct { ID string `gorm:"primaryKey;size:26" json:"id"` }      // ULID, set in BeforeCreate
type Slugged struct { ID; Slug string `gorm:"uniqueIndex;size:255" json:"slug"` } // slug from SlugSource()
type Timestamps struct { CreatedAt time.Time `json:"created_at"`; UpdatedAt time.Time `json:"updated_at"` }
type SoftDelete struct { DeletedAt gorm.DeletedAt `gorm:"index" json:"-"` }
type JSON[T any] struct { V T }                 // jsonb column with Scan/Value and huma schema of T
func Ptr[T any](v T) *T
type IDGen interface { New() string }           // ULID default; injectable for tests
type Clock interface { Now() time.Time }        // UTC; injectable for tests
```

- `CreatedAt` and `UpdatedAt` are values, not pointers. Pointers make cursors and ETags awkward, and every
  row has them. GORM sets them through `NowFunc`, and `model` provides a UTC `NowFunc`.
- Today's `Base.BeforeUpdate` sets local `time.Now()`, which disagrees with the UTC `NowFunc`. Removed.

## enum

From: ksa `platform/enums` (`Role`, `OrgRole`, `MediaStatus`, ... each with `Valid()`).

```go
type Enum[T ~string] struct{ values []T }
func Of[T ~string](values ...T) Enum[T]
func (e Enum[T]) Valid(v T) bool
func (e Enum[T]) Schema() *huma.Schema   // enum list in OpenAPI
```

A consumer declares `var Roles = enum.Of(RoleAdmin, RoleUser)` and uses `Roles.Valid(r)` and
`enum:"..."`-free schemas.

## page

Replaces: `dtos.PaginationInput`, `dtos.PResp`, `httpx.List`, `httpx.LinkHeader`, `util/cursor_pagination.go`,
`generic/query-helpers-cursor.go`.

```go
type Query struct {
    Limit  int    `query:"_limit" default:"25" minimum:"1" maximum:"100"`
    Page   int    `query:"_page" default:"1" minimum:"1"`
    Cursor string `query:"_cursor"`
    Sort   string `query:"_sort"`       // checked against the allowlist of the query type
    Count  bool   `query:"_count" default:"true"`
}
type Meta struct { Total *int64 `json:"total,omitempty"`; Limit, Offset int; NextCursor, PrevCursor string `json:",omitempty"` }
type Sorts map[string]Sort                       // public name -> column + default direction
func Link(self *url.URL, m Meta) string          // RFC 8288 with _limit/_page/_cursor (fixes today's limit/offset mismatch)
type Signer interface { Sign([]byte) string; Verify(string) ([]byte, error) } // HMAC-SHA256 default
```

- Cursors encode a typed value (JSON) of the sort column and the id, plus the sort name, direction and a
  hash of the filters, then HMAC-sign it.
- A cursor whose sort or filters differ from the request, or that does not verify, is a 400
  `page.invalid_cursor`.
- A nil sort value (a NULL column) is encoded explicitly and ordered with `NULLS LAST`. That fixes today's
  panic on nil pointer fields.

## repo

Replaces: `generic/query-db.go`, `query-repository.go`, `Opt`, `WhereStr`, `KeyArr`, `db-errors.go`.
From: harmony's direct `Db*` use (about 300 call sites) and ksa's `ScopedList`/`ScopedGet`.

```go
type Repo[T any] struct { /* *gorm.DB, schema info, scopes */ }
func New[T any](db *gorm.DB, opts ...Option) *Repo[T]

func (r *Repo[T]) Get(ctx context.Context, id string, o ...Read) (T, error)
func (r *Repo[T]) Find(ctx context.Context, where Where, o ...Read) (T, error)
func (r *Repo[T]) List(ctx context.Context, q page.Query, where Where, o ...Read) ([]T, page.Meta, error)
func (r *Repo[T]) Create(ctx context.Context, v *T) error
func (r *Repo[T]) Patch(ctx context.Context, id string, body any, o ...Write) (T, error) // Omittable columns, If-Match
func (r *Repo[T]) Delete(ctx context.Context, id string, o ...Write) error
func (r *Repo[T]) Count(ctx context.Context, where Where) (int64, error)
func (r *Repo[T]) WithTx(tx *gorm.DB) *Repo[T]

type Scope interface { Apply(ctx context.Context, db *gorm.DB) (*gorm.DB, error) } // tenant, owner, soft delete
type Where struct { Eq map[string]any; In map[string][]any; Search string; Tags page.Tags; Raw []clause.Expression }
func Tx(ctx context.Context, db *gorm.DB, fn func(ctx context.Context, tx *gorm.DB) error) error
```

Rules:
- Every column name that reaches SQL (`Eq`/`In` keys, sort, search columns, scope keys) is resolved through
  the GORM schema of `T`. Unknown names are an error, never raw SQL. This replaces the regex checks and
  closes the `InQueries`, `PrefixColLike` and `Select` holes.
- `Raw` takes `clause.Expression` values for the cases that need SQL, written by the developer.
- Errors are `*errs.Error` via `pgerr.Translate`. "Not found" is `errs.NotFound`, never a GORM sentinel.
- Scopes run on reads **and** writes. A repo built with a tenant scope cannot update or delete another
  tenant's row. Tests cover PATCH and DELETE.
- No `Debug` flag in the API. SQL logging is a GORM logger choice made by the app.
- Full-text search uses `plainto_tsquery` with a configurable dictionary. Dates use half-open ranges
  (`>= start AND < end+1day`).

## crud

Replaces: the five controller families, `generic/handler.SetupAuthCrudRoutes`, `dtos.HumaResponse`,
`HumaReturn*`, `HumaReqBody*`, `HumaInputId*`.

```go
type Item[T any] struct { Body T; ETag string `header:"ETag"`; Location string `header:"Location"`; Status int }
type List[T any] struct { Body []T; Page page.Meta `json:"page"`; Link string `header:"Link"`; Total string `header:"X-Total-Count"` }
// wire shape: {"body": ...} and {"body": [...], "page": {...}}; see D3

type Controller[T, C, U any, Q page.Querier] struct { Repo *repo.Repo[T]; Path string; ... }
func (c *Controller[T,C,U,Q]) Get(ctx, *GetIn) (*Item[T], error)        // ETag, If-None-Match
func (c *Controller[T,C,U,Q]) List(ctx, *Q) (*List[T], error)            // Link, X-Total-Count
func (c *Controller[T,C,U,Q]) Create(ctx, *CreateIn[C]) (*Item[T], error) // 201 + Location
func (c *Controller[T,C,U,Q]) Patch(ctx, *PatchIn[U]) (*Item[T], error)   // merge patch, If-Match
func (c *Controller[T,C,U,Q]) Delete(ctx, *DeleteIn) (*struct{}, error)   // 204

type Routes struct { Tag, Prefix string; Get, List, Create, Patch, Delete ops.Access } // nil = not exposed
func Register[T, C, U any, Q page.Querier](api huma.API, c *Controller[T,C,U,Q], r Routes, a ops.Authorizer)
```

Rules:
- `Register` builds operation ids (`<Prefix>-Get`, ...), checks them against the `ops` registry, and attaches
  the authorizer middleware with the declared roles. A module's `routes.go` shrinks to one call plus its
  custom routes.
- Inputs carry no `Authorization` header field. Auth is a security scheme on the operation, not a parameter
  on every input, so the OpenAPI document stays clean.
- Decorators have one shape, `type Handler[I, O any] func(context.Context, *I) (*O, error)`, so
  `audit.Record`, `media.Track` and `idempotency.Require` wrap any handler, generic or custom.

## ops

From: goapi2 `platform/ops`, ksa `OperationMap` (369 refs), harmony `models/ops` (12 files), gocmn
`consts.OperationId`.

```go
type OperationID string
type Access struct { Roles []string; Public bool; Description string }
type Registry struct { /* id -> Access */ }
func (r *Registry) Add(id OperationID, a Access) error   // duplicate id = error (startup fails)
func (r *Registry) All() map[OperationID]Access          // for an access catalogue endpoint or docs
type Authorizer interface { Authorize(ctx context.Context, id OperationID, a Access) error }
func Guard(a Authorizer, id OperationID, acc Access) func(huma.Context, func(huma.Context)) // huma middleware
```

goauth (or any auth library) implements `Authorizer`. Its errors become problems with `WWW-Authenticate`
on 401 (goauth v0.2.0 already does this).

## scope

From: ksa `ScopedList`/`UserScope`/`RegisterCreatedByHook`, harmony's 31 `verifyOwnership` copies and `orgflow`.

```go
func Tenant(column string, from func(ctx context.Context) (string, bool)) repo.Scope // org/company id from the caller
func Owner(column string, from func(ctx context.Context) (string, bool)) repo.Scope  // created_by = caller
func CreatedBy(db *gorm.DB, column string, from func(ctx context.Context) (string, bool)) // GORM create hook
```

- A missing tenant or owner in the context fails closed: 401 if unauthenticated, 403 otherwise.
- An admin bypass is explicit (`scope.Unless(isAdmin, s)`), never implicit.

## audit

From: ksa `platform/audit` (hash chain, `AuditedCRUD`, admin routes); harmony and goapi2 `AuditLog` models.

```go
type Entry struct { model.ID; At time.Time; Actor, Action, TargetType, TargetID, ScopeType, ScopeID, Outcome, Reason, CorrelationID string; Payload model.JSON[map[string]any]; PrevHash, Hash string }
type Writer interface { Write(ctx context.Context, e Entry) error }
func NewGormWriter(db *gorm.DB, opts ...Option) Writer     // Option: WithHashChain()
func Record[I, O any](w Writer, action string, target func(*I, *O) (typ, id string)) crud.Decorator[I, O]
func Verify(ctx context.Context, db *gorm.DB) (ChainStatus, error)
```

The chain head is updated with `SELECT ... FOR UPDATE` in the same transaction as the entry.

## media

From: ksa `platform/media`, harmony `0_general/media` and `upload`, goapi2 `modules/media` (three copies:
upload, usage rows, `SyncAfterSave`/`RemoveAfterDelete` hooks).

```go
type Media struct { model.ID; Key, URL, Mime, OriginalName, UploadedBy string; Size int64; Status Status; CreatedAt time.Time }
type Usage struct { model.ID; MediaID, OwnerType, OwnerID string; IsCover bool; SortOrder int }
type Service struct { /* storage.Store, *gorm.DB, policy */ }
func (s *Service) Upload(ctx context.Context, f storage.File, by string) (Media, error)
func (s *Service) Sync(ctx context.Context, ownerType, ownerID string, texts ...string) error // keys referenced in rich text
func (s *Service) Remove(ctx context.Context, ownerType, ownerID string) error
func Track[I, T any](s *Service, ownerType string, fields func(T) (id string, texts []string)) crud.Decorator[I, crud.Item[T]]
func Models() []any
```

Uploads go through `storage.Validate`, which sniffs content, blocks active content and enforces a size
limit per policy rather than a global constant.

## outbox

From: ksa email outbox and cyberrange mail outbox; the outbox inside harmony's payments library.

```go
type Message struct { model.ID; Topic, Key string; Payload model.JSON[json.RawMessage]; Attempts int; NextAt, SentAt *time.Time; LastError string }
func Enqueue(ctx context.Context, tx *gorm.DB, topic, key string, payload any) error // same tx as the business write
type Dispatcher interface { Dispatch(ctx context.Context, m Message) error }
func Run(ctx context.Context, db *gorm.DB, d Dispatcher, opts Options) error // SKIP LOCKED batches, backoff
```

## idempotency

From: harmony's hand-built payment keys (`harmony:booking:<id>:<cents>:<bps>`).

```go
func Require[I, O any](s Store, opts Options) crud.Decorator[I, O]   // Idempotency-Key header (IETF draft)
type Store interface { // memory impl in core, Redis in kv/redis
    Begin(ctx context.Context, key, fingerprint string, ttl time.Duration) (Record, bool, error)
    Complete(ctx context.Context, key string, status int, headers http.Header, body []byte) error
}
```

Behaviour:
- Same key and same request fingerprint returns the stored response.
- Same key with a different body answers 422 `idempotency.key_reused`.
- Same key while the first request is still running answers 409 `idempotency.in_progress`.
- A missing key on a route that requires one answers 400.

## ratelimit

Replaces: `server/ratelimit` (Fiber-bound).

- A huma middleware with a `Store` interface: memory with stale-key eviction in core, Redis in `kv/redis`.
- Keyed by a `KeyFunc`. The default key is the client IP from trusted proxies, the same rules as goauth
  v0.2.0.
- Sends `Retry-After` and `RateLimit-*` headers.

## storage, mail, push, kv

Interfaces in core, implementations in integration modules:

```go
type Store interface {
    Put(ctx context.Context, key string, r io.Reader, meta Meta) (Object, error)
    Get(ctx context.Context, key string) (io.ReadCloser, Object, error)
    Delete(ctx context.Context, key string) error
    PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
    PresignPut(ctx context.Context, key string, ttl time.Duration, meta Meta) (string, error)
}
type Sender interface { Send(ctx context.Context, m Message) error }  // mail; push has its own Message
type KV interface { Get/Set/Delete/GetDel(ctx, ...) ; ErrNotFound }  // GetDel on a missing key is ErrNotFound, not a failure
```

Provider rules:
- `storage/disk` creates files with `O_EXCL` and random names, so there are no overwrites, and always uses
  `SafeJoin`.
- Every provider sanitises keys the same way.
- Mail templates come from an `fs.FS` that is actually used (today the `embed.FS` is discarded), and SMTP auth
  takes a username.

## config

Replaces: `config.LoadConfigT`, `LoadConfigTParam` and the vendor structs in core.
From: ksa `platform/config/koanf.go`.

```go
func Load[T any](opts ...Option) (T, error) // dotenv, .env.<ENV>, OS env; strict; hooks; calls T.Validate()
func Redact(v any) string                    // fields tagged secret:"true" shown as ****
type Validator interface { Validate() error }
```

- Optional fields carry `optional:"true"`. Today strict mode makes the pool settings mandatory.
- Duplicate keys in one struct are a load error, which catches today's duplicate `FILE_SERVE_URL`.

## logx, telemetry

- `logx.Handler(next slog.Handler) slog.Handler` adds `correlation_id`, `trace_id` and `span_id` from the
  context.
- `logx.Guard(ctx, name, fn)` runs a goroutine and logs instead of crashing on panic (from ksa `obs`).
- `telemetry` (its own module):
  - `Setup(ctx, Config) (shutdown func(context.Context) error, err error)` sets traces, metrics and logs over
    OTLP (gRPC or HTTP).
  - The sampler is configurable (`ParentBased(TraceIDRatio)`).
  - Installing the global providers and the slog default is an explicit option, not a side effect.

## health, app

```go
type Check struct { Name string; Timeout time.Duration; Fn func(context.Context) error }
func Register(api huma.API, checks ...Check)        // GET /healthz (no checks), GET /readyz (all checks, 503 on failure)
func Run(ctx context.Context, cs ...Component) error // Component{Name; Start(ctx) error; Stop(ctx) error}
```

## archtest, openapitest, atlasx, testkit

These are the repo tooling all three consumers copy between themselves.

- `archtest`: functions a consumer calls from its own `src/arch` tests:
  - `Layers(t, rules)` (import layers and allowed cross-module edges).
  - `FileNames(t, opts)` (no package prefix, no build-constraint suffixes).
  - `GormPitfalls(t)` (no `@x::type`, no non-zero `default:` tags, `.Rows()` ratchet).
  - `NoImport(t, from, pkg)`, for example "modules never import goauth".
- `openapitest.Committed(t, generate func() []byte, path string)`: the "committed spec is current" test.
- `atlasx.Loader(models []any, sqlFiles ...string)` prints the desired schema for Atlas, appends hand-written SQL
  and rejects forbidden statements (from harmony's loader).
- `testkit` (its own module: testcontainers):
  - `Postgres(t)` / `Redis(t)`: one long-lived container pair per machine, a cloned template database per test
    binary (goapi2's `pgshared`).
  - `Truncate(t, db, models...)` refuses non-test databases.
  - `HumaAPI(t, ...)`.
  - `CRUDContract(t, api, path, sample)` (from harmony's contract test).
