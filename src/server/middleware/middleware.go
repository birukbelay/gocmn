package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/birukbelay/gocmn/src/consts"
	"github.com/birukbelay/gocmn/src/crypto"
	"github.com/birukbelay/gocmn/src/httpx"
	"github.com/birukbelay/gocmn/src/util"
	"github.com/danielgtaylor/huma/v2"
	"github.com/golang-jwt/jwt/v5"
	zlog "github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// TokenVerifier handles cryptographic JWT verification
type TokenVerifier interface {
	VerifyToken(token string) (crypto.CustomClaims, error)
}

type AuthMiddleware struct {
	verifier   TokenVerifier
	revocation RevocationStore     // Optional (can be nil)
	roles      DynamicRoleResolver // Optional (can be nil for static token claims)
}

// RevocationStore checks if a session or token has been invalidated in Redis
type RevocationStore interface {
	IsRevoked(ctx context.Context, sessionID string) (bool, error)
	IsTokenBlacklisted(ctx context.Context, tokenID string) (bool, error)
}

// DynamicRoleResolver checks database/cache for up-to-date roles & permissions
type DynamicRoleResolver interface {
	GetUserRoles(ctx context.Context, companyID, userID string) ([]string, error)
	HasPermission(ctx context.Context, companyID, userID string, operationID consts.OperationId) (bool, error)
}

func NewAuthMiddleware(verifier TokenVerifier, revocation RevocationStore, roles DynamicRoleResolver) *AuthMiddleware {
	return &AuthMiddleware{
		verifier:   verifier,
		revocation: revocation,
		roles:      roles,
	}
}

type JWTTokenVerifier struct {
	accessSecret string
}

func NewJWTTokenVerifier(accessSecret string) *JWTTokenVerifier {
	return &JWTTokenVerifier{accessSecret: accessSecret}
}
func (v *JWTTokenVerifier) VerifyToken(token string) (crypto.CustomClaims, error) {
	claims, ok, err := crypto.Valid(token, v.accessSecret)
	if !ok || err != nil {
		return crypto.CustomClaims{}, fmt.Errorf("invalid token: %w", err)
	}
	return claims, nil
}

// 1. Trace Middleware
func (m *AuthMiddleware) Trace(operationID consts.OperationId) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		span := trace.SpanFromContext(ctx.Context())
		if span != nil && span.IsRecording() && operationID != "" {
			span.SetAttributes(attribute.String("http.operation_id", operationID.Str()))
		}
		next(ctx)
	}
}

// Failures are answered as problem+json with stable codes (httpx.CodeUnauthenticated,
// CodeForbidden, CodeTokenRevoked). 401 carries a WWW-Authenticate: Bearer
// challenge (RFC 6750); an authenticated caller who is not permitted gets 403.

// unauthenticated answers 401 with a Bearer challenge. errCode is the RFC 6750
// error value ("invalid_token") or "" when no credentials were presented.
func unauthenticated(ctx huma.Context, code, detail, errCode, errDesc string) {
	challenge := "Bearer"
	if errCode != "" {
		challenge += fmt.Sprintf(` error=%q`, errCode)
		if errDesc != "" {
			challenge += fmt.Sprintf(`, error_description=%q`, errDesc)
		}
	}
	p := httpx.NewProblem(ctx.Context(), http.StatusUnauthorized, code, detail).WithHeader("WWW-Authenticate", challenge)
	httpx.WriteProblem(ctx, p)
}

func forbidden(ctx huma.Context) {
	httpx.WriteProblem(ctx, httpx.NewProblem(ctx.Context(), http.StatusForbidden, httpx.CodeForbidden,
		"You do not have permission to perform this action."))
}

// bearerToken extracts the token of an "Authorization: Bearer <token>" header.
func bearerToken(h string) (string, bool) {
	scheme, tok, ok := strings.Cut(strings.TrimSpace(h), " ")
	tok = strings.TrimSpace(tok)
	if !ok || !strings.EqualFold(scheme, "Bearer") || tok == "" || tok == "undefined" || tok == "null" || strings.Contains(tok, " ") {
		return "", false
	}
	return tok, true
}

// 2. Authenticate Middleware (Handles JWT + Redis Revocation)
func (m *AuthMiddleware) Authenticate() func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if strings.TrimSpace(ctx.Header("Authorization")) == "" {
			unauthenticated(ctx, httpx.CodeUnauthenticated, "Authentication is required.", "", "")
			return
		}
		token, ok := bearerToken(ctx.Header("Authorization"))
		if !ok {
			unauthenticated(ctx, httpx.CodeUnauthenticated, "Send the access token as 'Authorization: Bearer <token>'.",
				"invalid_request", "malformed Authorization header")
			return
		}
		claims, err := m.verifier.VerifyToken(token)
		if err != nil {
			desc := "the access token is invalid"
			if errors.Is(err, jwt.ErrTokenExpired) {
				desc = "the access token expired"
			}
			unauthenticated(ctx, httpx.CodeUnauthenticated, "The access token is invalid or has expired.", "invalid_token", desc)
			return
		}
		// Redis Revocation Check
		if m.revocation != nil && claims.SessionId != "" {
			revoked, rerr := m.revocation.IsRevoked(ctx.Context(), claims.SessionId)
			if rerr != nil {
				// fail closed: if we cannot tell, refuse the request
				zlog.Error().Err(rerr).Str("session_id", claims.SessionId).Str("correlation_id", httpx.CorrelationID(ctx.Context())).
					Msg("revocation check failed, rejecting request")
				p := httpx.NewProblem(ctx.Context(), http.StatusServiceUnavailable, httpx.CodeUnavailable,
					"The session could not be verified right now. Retry shortly.").WithRetryAfter(time.Second)
				httpx.WriteProblem(ctx, p)
				return
			}
			if revoked {
				unauthenticated(ctx, httpx.CodeTokenRevoked, "This session has been revoked. Sign in again.",
					"invalid_token", "the session was revoked")
				return
			}
		}
		ctx = huma.WithValue(ctx, consts.CtxClaims.Str(), claims)
		ctx = huma.WithValue(ctx, consts.CTXCompany_ID.Str(), claims.CompanyId)
		ctx = huma.WithValue(ctx, consts.CTXUser_ID.Str(), claims.UserId)
		next(ctx)
	}
}

// 3. Authorize Middleware (Static claims check OR Dynamic DB check)
func (m *AuthMiddleware) Authorize(operationID consts.OperationId, allowedRoles []string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if len(allowedRoles) == 0 {
			next(ctx)
			return
		}
		claims, ok := ctx.Context().Value(consts.CtxClaims.Str()).(crypto.CustomClaims)
		if !ok {
			unauthenticated(ctx, httpx.CodeUnauthenticated, "Authentication is required.", "", "")
			return
		}
		// If dynamic DB role checking is enabled:
		if m.roles != nil {
			allowed, err := m.roles.HasPermission(ctx.Context(), claims.CompanyId, claims.UserId, operationID)
			if err != nil {
				zlog.Error().Err(err).Str("correlation_id", httpx.CorrelationID(ctx.Context())).Msg("permission check failed, rejecting request")
				httpx.WriteProblem(ctx, httpx.NewProblem(ctx.Context(), http.StatusServiceUnavailable, httpx.CodeUnavailable,
					"Permissions could not be verified right now. Retry shortly.").WithRetryAfter(time.Second))
				return
			}
			if !allowed {
				forbidden(ctx)
				return
			}
			next(ctx)
			return
		}
		// Fallback to static JWT Claims Role check:
		if !util.ElementExists(claims.Role, allowedRoles...) {
			forbidden(ctx)
			return
		}
		next(ctx)
	}
}

// 4. AuthorizeOrg Middleware: the token must carry a company, user and org role,
// and (when allowedRoles is not empty) the org role must be one of them.
// Static claims only; there is no dynamic resolver for org roles.
func (m *AuthMiddleware) AuthorizeOrg(operationID consts.OperationId, allowedRoles []string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		claims, ok := ctx.Context().Value(consts.CtxClaims.Str()).(crypto.CustomClaims)
		if !ok {
			unauthenticated(ctx, httpx.CodeUnauthenticated, "Authentication is required.", "", "")
			return
		}
		if claims.CompanyId == "" || claims.OrgRole == "" || claims.UserId == "" {
			forbidden(ctx)
			return
		}
		if len(allowedRoles) > 0 && !util.ElementExists(claims.OrgRole, allowedRoles...) {
			forbidden(ctx)
			return
		}
		next(ctx)
	}
}
