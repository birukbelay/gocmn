package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/birukbelay/gocmn/src/consts"
	"github.com/birukbelay/gocmn/src/crypto"
	"github.com/birukbelay/gocmn/src/util"
	"github.com/danielgtaylor/huma/v2"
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

// 2. Authenticate Middleware (Handles JWT + Redis Revocation)
func (m *AuthMiddleware) Authenticate() func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		authHeader := ctx.Header("Authorization")
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[1] == "" || parts[1] == "undefined" || parts[1] == "null" {
			ctx.SetStatus(http.StatusForbidden)
			_, _ = ctx.BodyWriter().Write([]byte("Token Not Valid"))
			return
		}
		claims, err := m.verifier.VerifyToken(parts[1])
		if err != nil {
			ctx.SetStatus(http.StatusForbidden)
			_, _ = ctx.BodyWriter().Write([]byte("Token Not Valid"))
			return
		}
		// Redis Revocation Check
		if m.revocation != nil && claims.SessionId != "" {
			revoked, rerr := m.revocation.IsRevoked(ctx.Context(), claims.SessionId)
			if rerr != nil {
				// fail closed: if we cannot tell, treat the session as revoked
				zlog.Error().Err(rerr).Str("session_id", claims.SessionId).Msg("revocation check failed, rejecting request")
				revoked = true
			}
			if revoked {
				ctx.SetStatus(http.StatusUnauthorized)
				_, _ = ctx.BodyWriter().Write([]byte("Session Revoked"))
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
		claimsVal := ctx.Context().Value(consts.CtxClaims.Str())
		claims, ok := claimsVal.(crypto.CustomClaims)
		if !ok {
			ctx.SetStatus(http.StatusUnauthorized)
			_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
			return
		}
		// If dynamic DB role checking is enabled:
		if m.roles != nil {
			allowed, err := m.roles.HasPermission(ctx.Context(), claims.CompanyId, claims.UserId, operationID)
			if err != nil || !allowed {
				ctx.SetStatus(http.StatusUnauthorized)
				_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
				return
			}
			next(ctx)
			return
		}
		// Fallback to static JWT Claims Role check:
		if !util.ElementExists(claims.Role, allowedRoles...) {
			ctx.SetStatus(http.StatusUnauthorized)
			_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
			return
		}
		next(ctx)
	}
}

// 3. Authorize Middleware (Static claims check OR Dynamic DB check)
func (m *AuthMiddleware) AuthorizeOrg(operationID consts.OperationId, allowedRoles []string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {

		claimsVal := ctx.Context().Value(consts.CtxClaims.Str())
		claims, ok := claimsVal.(crypto.CustomClaims)
		if !ok {
			ctx.SetStatus(http.StatusUnauthorized)
			_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
			return
		}
		if claims.CompanyId == "" || claims.OrgRole == "" || claims.UserId == "" {
			ctx.SetStatus(http.StatusUnauthorized)
			_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
			return
		}
		if len(allowedRoles) == 0 {
			next(ctx)
			return
		}
		// If dynamic DB role checking is enabled:
		// if m.roles != nil {
		// 	allowed, err := m.roles.HasPermission(ctx.Context(), claims.CompanyId, claims.UserId, operationID)
		// 	if err != nil || !allowed {
		// 		ctx.SetStatus(http.StatusUnauthorized)
		// 		_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
		// 		return
		// 	}
		// 	next(ctx)
		// 	return
		// }

		// Fallback to static JWT Claims Role check:
		if !util.ElementExists(claims.OrgRole, allowedRoles...) {
			ctx.SetStatus(http.StatusUnauthorized)
			_, _ = ctx.BodyWriter().Write([]byte("Not Authorized"))
			return
		}
		next(ctx)
	}
}
