package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/birukbelay/gocmn/src/consts"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/generic"
	"github.com/danielgtaylor/huma/v2"
)

// CrudAction identifies the standard CRUD operations
type CrudAction int

const (
	ActionList CrudAction = 1 << iota
	ActionCreate
	ActionGetOne
	ActionUpdate
	ActionDelete
	ActionCount
	ActionAll      = ActionList | ActionCreate | ActionGetOne | ActionUpdate | ActionDelete | ActionCount
	ActionReadOnly = ActionList | ActionGetOne | ActionCount
)

type AuthStrategy int

const (
	StrategyDefault AuthStrategy = iota
	StrategyAuth
	StrategyNoAuth
)

// ActionConfig allows per-endpoint customization
type ActionConfig struct {
	Disabled     bool
	OperationID  consts.OperationId
	Description  string
	Summary      string
	Middlewares  huma.Middlewares
	AuthStrategy AuthStrategy
}

// CrudRouterConfig defines overall configuration for the resource routes
type CrudRouterConfig struct {
	BasePath     string
	IdParam      string // Default: "{id}"
	Tags         []string
	Middlewares  huma.Middlewares // Applied to all enabled routes
	AuthStrategy AuthStrategy     // Default: StrategyAuth

	// Per-action settings
	List   ActionConfig
	Create ActionConfig
	GetOne ActionConfig
	Update ActionConfig
	Delete ActionConfig
	Count  ActionConfig
}

// CrudOps defines operation IDs for all 6 CRUD actions
type CrudOps struct {
	List      consts.OperationId
	Create    consts.OperationId
	GetOne    consts.OperationId
	UpdateOne consts.OperationId
	DeleteOne consts.OperationId
	Count     consts.OperationId
}

// Option is a functional option for CrudRouterConfig
type Option func(*CrudRouterConfig)

func WithOps(crudOps CrudOps) Option {
	return func(c *CrudRouterConfig) {
		if crudOps.List != "" {
			c.List.OperationID = crudOps.List
		}
		if crudOps.Create != "" {
			c.Create.OperationID = crudOps.Create
		}
		if crudOps.GetOne != "" {
			c.GetOne.OperationID = crudOps.GetOne
		}
		if crudOps.UpdateOne != "" {
			c.Update.OperationID = crudOps.UpdateOne
		}
		if crudOps.DeleteOne != "" {
			c.Delete.OperationID = crudOps.DeleteOne
		}
		if crudOps.Count != "" {
			c.Count.OperationID = crudOps.Count
		}
	}
}

func WithTags(tags ...string) Option {
	return func(c *CrudRouterConfig) { c.Tags = tags }
}

func WithIdParam(param string) Option {
	return func(c *CrudRouterConfig) { c.IdParam = param }
}

func WithGlobalMiddleware(m ...func(ctx huma.Context, next func(huma.Context))) Option {
	return func(c *CrudRouterConfig) { c.Middlewares = append(c.Middlewares, m...) }
}

// func WithOpsMap(opsMap map[consts.OperationId]models.OperationAccess) Option {
// 	return func(c *CrudRouterConfig) { c.OpsMap = opsMap }
// }

// WithAuthStrategy sets the global default auth strategy for all enabled actions
func WithAuthStrategy(strategy AuthStrategy) Option {
	return func(c *CrudRouterConfig) {
		c.AuthStrategy = strategy
	}
}

// WithActionAuthStrategy overrides the auth strategy for a specific action
func WithActionAuthStrategy(action CrudAction, strategy AuthStrategy) Option {
	return func(c *CrudRouterConfig) {
		if (action & ActionList) != 0 {
			c.List.AuthStrategy = strategy
		}
		if (action & ActionCreate) != 0 {
			c.Create.AuthStrategy = strategy
		}
		if (action & ActionGetOne) != 0 {
			c.GetOne.AuthStrategy = strategy
		}
		if (action & ActionUpdate) != 0 {
			c.Update.AuthStrategy = strategy
		}
		if (action & ActionDelete) != 0 {
			c.Delete.AuthStrategy = strategy
		}
		if (action & ActionCount) != 0 {
			c.Count.AuthStrategy = strategy
		}
	}
}

func isActionAllowed(action CrudAction, allowedRoutes []CrudAction) bool {
	for _, a := range allowedRoutes {
		if (a & action) != 0 {
			return true
		}
	}
	return false
}

func getEffectiveStrategy(actionStrategy, globalStrategy AuthStrategy) AuthStrategy {
	if actionStrategy == StrategyAuth || actionStrategy == StrategyNoAuth {
		return actionStrategy
	}
	if globalStrategy == StrategyNoAuth {
		return StrategyNoAuth
	}
	return StrategyAuth // Default is StrategyAuth
}

func resolveOperationID(opID consts.OperationId, basePath, action string) string {
	if opID != "" {
		return opID.Str()
	}
	return basePath + "-" + action
}

// SetupAuthCrudRoutes sets up standard CRUD routes for a generic auth controller.
// Routes are disabled by default; only actions specified in allowedRoutes are registered.
// StrategyAuth uses Auth* handlers; StrategyNoAuth uses UnAuth* handlers.
// A successful create answers 201 with a Location header (BasePath/<id>); update and
// delete answer 200; an update or delete that matches no row is a 404.
// If OperationID is not provided, it defaults to "<basePath>-<action>" (e.g. "/api/v1/roles-list").
func SetupAuthCrudRoutes[T any, C generic.Settable, U, F any, Q generic.Queryable[F]](
	api huma.API,
	basePath string,
	handler *generic.IGenericAuthController[T, C, U, F, Q],
	allowedRoutes []CrudAction,
	opts ...Option,
) {
	cfg := CrudRouterConfig{
		BasePath:     basePath,
		IdParam:      "{id}",
		AuthStrategy: StrategyAuth, // Default is StrategyAuth
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	pathWithId := fmt.Sprintf("%s/%s", cfg.BasePath, cfg.IdParam)
	pathCount := fmt.Sprintf("%s/count", cfg.BasePath)

	buildMiddlewares := func(opId consts.OperationId, routeMws huma.Middlewares) huma.Middlewares {
		var mws huma.Middlewares
		mws = append(mws, cfg.Middlewares...)
		mws = append(mws, routeMws...)
		return mws
	}

	// 1. LIST
	if isActionAllowed(ActionList, allowedRoutes) && !cfg.List.Disabled {
		op := huma.Operation{
			OperationID: resolveOperationID(cfg.List.OperationID, cfg.BasePath, "list"),
			Description: cfg.List.Description,
			Summary:     cfg.List.Summary,
			Method:      http.MethodGet,
			Path:        cfg.BasePath,
			Tags:        cfg.Tags,
			Middlewares: buildMiddlewares(cfg.List.OperationID, cfg.List.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.List.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, handler.UnAuthOffsetPaginated)
		} else {
			huma.Register(api, op, handler.AuthOffsetPaginated)
		}
	}

	// 2. CREATE
	if isActionAllowed(ActionCreate, allowedRoutes) && !cfg.Create.Disabled {
		op := huma.Operation{
			OperationID:   resolveOperationID(cfg.Create.OperationID, cfg.BasePath, "create"),
			Description:   cfg.Create.Description,
			Summary:       cfg.Create.Summary,
			Method:        http.MethodPost,
			Path:          cfg.BasePath,
			Tags:          cfg.Tags,
			DefaultStatus: http.StatusCreated,
			Middlewares:   buildMiddlewares(cfg.Create.OperationID, cfg.Create.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.Create.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, func(ctx context.Context, in *dtos.HumaReqBody[C]) (*dtos.HumaResponse[dtos.GResp[T]], error) {
				r, err := handler.UnAuthCreateOne(ctx, in)
				return dtos.WithLocation(r, cfg.BasePath), err
			})
		} else {
			huma.Register(api, op, func(ctx context.Context, in *dtos.HumaReqBody[C]) (*dtos.HumaResponse[dtos.GResp[T]], error) {
				r, err := handler.AuthCreateOne(ctx, in)
				return dtos.WithLocation(r, cfg.BasePath), err
			})
		}
	}

	// 3. GET ONE
	if isActionAllowed(ActionGetOne, allowedRoutes) && !cfg.GetOne.Disabled {
		op := huma.Operation{
			OperationID: resolveOperationID(cfg.GetOne.OperationID, cfg.BasePath, "get-one"),
			Description: cfg.GetOne.Description,
			Summary:     cfg.GetOne.Summary,
			Method:      http.MethodGet,
			Path:        pathWithId,
			Tags:        cfg.Tags,
			Middlewares: buildMiddlewares(cfg.GetOne.OperationID, cfg.GetOne.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.GetOne.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, handler.UnAuthGetOneById)
		} else {
			huma.Register(api, op, handler.AuthGetOneById)
		}
	}

	// 4. UPDATE
	if isActionAllowed(ActionUpdate, allowedRoutes) && !cfg.Update.Disabled {
		op := huma.Operation{
			OperationID: resolveOperationID(cfg.Update.OperationID, cfg.BasePath, "update"),
			Description: cfg.Update.Description,
			Summary:     cfg.Update.Summary,
			Method:      http.MethodPatch,
			Path:        pathWithId,
			Tags:        cfg.Tags,
			Middlewares: buildMiddlewares(cfg.Update.OperationID, cfg.Update.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.Update.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, handler.UnAuthUpdateOneById)
		} else {
			huma.Register(api, op, handler.AuthUpdateOneById)
		}
	}

	// 5. DELETE
	if isActionAllowed(ActionDelete, allowedRoutes) && !cfg.Delete.Disabled {
		op := huma.Operation{
			OperationID: resolveOperationID(cfg.Delete.OperationID, cfg.BasePath, "delete"),
			Description: cfg.Delete.Description,
			Summary:     cfg.Delete.Summary,
			Method:      http.MethodDelete,
			Path:        pathWithId,
			Tags:        cfg.Tags,
			Middlewares: buildMiddlewares(cfg.Delete.OperationID, cfg.Delete.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.Delete.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, handler.UnAuthDeleteOneByID)
		} else {
			huma.Register(api, op, handler.AuthDeleteOneByID)
		}
	}

	// 6. COUNT
	if isActionAllowed(ActionCount, allowedRoutes) && !cfg.Count.Disabled {
		op := huma.Operation{
			OperationID: resolveOperationID(cfg.Count.OperationID, cfg.BasePath, "count"),
			Description: cfg.Count.Description,
			Summary:     cfg.Count.Summary,
			Method:      http.MethodGet,
			Path:        pathCount,
			Tags:        cfg.Tags,
			Middlewares: buildMiddlewares(cfg.Count.OperationID, cfg.Count.Middlewares),
		}

		strat := getEffectiveStrategy(cfg.Count.AuthStrategy, cfg.AuthStrategy)
		if strat == StrategyNoAuth {
			huma.Register(api, op, func(ctx context.Context, filter *F) (*dtos.HumaResponse[dtos.GResp[int64]], error) {
				if filter == nil {
					var empty F
					return handler.UnAuthCountRecords(ctx, empty)
				}
				return handler.UnAuthCountRecords(ctx, *filter)
			})
		} else {
			huma.Register(api, op, func(ctx context.Context, filter *F) (*dtos.HumaResponse[dtos.GResp[int64]], error) {
				if filter == nil {
					var empty F
					return handler.AuthCountRecords(ctx, empty)
				}
				return handler.AuthCountRecords(ctx, *filter)
			})
		}
	}
}

/*
USAGE

func SetupRoleRoutes(humaRouter huma.API, cmnServ *providers.IProviderS, serv *Service) {
	genericController := NewHandler(serv)
	generic_router.SetupAuthCrudRoutes(
		humaRouter,
		consts.ApiV1+"/03-paths",
		genericController.GHandler,
		// Explicitly whitelist the routes to enable:
		[]generic_router.CrudAction{
			generic_router.ActionList,
			generic_router.ActionCreate,
			generic_router.ActionGetOne,
			generic_router.ActionUpdate,
			generic_router.ActionDelete,
			generic_router.ActionCount, // <-- Enables GET /api/v1/03-paths/count
		},
		generic_router.WithTags("03-company_roles"),
		// Operation IDs are optional now! If omitted, they default to "/api/v1/03-roles-list", etc.
		// You can still provide WithOps if you want to use custom consts.OperationId:
		generic_router.WithOps(generic_router.CrudOps{
			List:      ops.ListCompanyRoles,
			Create:    ops.CreateRole,
			GetOne:    ops.GetOneRole,
			UpdateOne: ops.UpdateOneRole,
			DeleteOne: ops.DeleteOneRole,
		}),
		generic_router.WithActionAuthStrategy(generic_router.ActionList, generic_router.StrategyNoAuth),
	)
}


*/
