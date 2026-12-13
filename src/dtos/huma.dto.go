package dtos

import (
	"net/http"
)

// HumaResponse is response To a request
type HumaResponse[T any] struct {
	Body      T `json:"body" doc:"response Body"`
	Status    int
	SetCookie []http.Cookie `header:"Set-Cookie"`
	// Location is set on 201 responses (see WithLocation); empty is not sent.
	Location string `header:"Location"`
	// ETag is the entity tag of the returned resource (RFC 9110 section 8.8.3); empty is not sent.
	// generic.PatchController sets it from the row's UpdatedAt.
	ETag string `header:"ETag"`
}

// HumaReqBody is
type HumaReqBody[T any] struct {
	Body T      `json:"body" doc:"response Body"`
	Auth string `header:"Authorization"`
}

// HumaInputId used for input with id only,  get & delete requests
type HumaInputId struct {
	ID   string `path:"id"`
	Auth string `header:"Authorization"`
}

// HumaReqBodyId used for input with id & body,  patch requests
type HumaReqBodyId[T any] struct {
	ID   string `path:"id"`
	Body T      `json:"body" doc:"request Body"`
	Auth string `header:"Authorization"`
}

// HumaInputIdConditional is HumaInputId with If-None-Match, for conditional GET (304 when the tag still matches).
type HumaInputIdConditional struct {
	ID          string `path:"id"`
	Auth        string `header:"Authorization"`
	IfNoneMatch string `header:"If-None-Match" doc:"Entity tag(s) from an earlier response; 304 when unchanged"`
}

// HumaReqBodyIdIfMatch is HumaReqBodyId with If-Match, for optimistic concurrency: the update is
// applied only while the resource still has that entity tag (412 otherwise). Optional.
type HumaReqBodyIdIfMatch[T any] struct {
	ID      string `path:"id"`
	Body    T      `json:"body" doc:"request Body"`
	Auth    string `header:"Authorization"`
	IfMatch string `header:"If-Match" doc:"Entity tag from an earlier response; the update fails with 412 if the resource changed since"`
}

type AuthParam struct {
	Auth string `header:"Authorization"`
}
