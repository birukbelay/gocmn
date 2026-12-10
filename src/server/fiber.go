package server

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/static"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	zlog "github.com/rs/zerolog/log"

	cmn "github.com/birukbelay/gocmn/src/logger"
	"github.com/birukbelay/gocmn/src/static/styles"
	"github.com/birukbelay/gocmn/version"
)

type FiberServer struct {
	Engine     *fiber.App
	HumaRouter huma.API
	ServerHost string
	ServerPort string
}
type ServerOpt struct {
	Origins []string

	// Optional hardening knobs; zero means the default.
	ReadTimeout  time.Duration // default 15s
	WriteTimeout time.Duration // default 15s
	IdleTimeout  time.Duration // default 60s
	BodyLimit    int           // bytes, default 10MB
	// DisableSecurityHeaders turns off the default X-Content-Type-Options,
	// X-Frame-Options, Referrer-Policy and X-XSS-Protection headers.
	DisableSecurityHeaders bool
}

const (
	defaultReadTimeout  = 15 * time.Second
	defaultWriteTimeout = 15 * time.Second
	defaultIdleTimeout  = 60 * time.Second
	defaultBodyLimit    = 10 * 1024 * 1024
)

// RequestIDHeader is the header used to propagate the request id.
const RequestIDHeader = "X-Request-ID"

// RequestIDKey is the fiber Locals key holding the request id.
const RequestIDKey = "requestid"

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// requestIDMiddleware propagates a sane incoming X-Request-ID or generates one.
func requestIDMiddleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		id := c.Get(RequestIDHeader)
		if !requestIDRe.MatchString(id) {
			id = ulid.Make().String()
		}
		c.Locals(RequestIDKey, id)
		c.Set(RequestIDHeader, id)
		return c.Next()
	}
}

func securityHeaders() fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("X-XSS-Protection", "0") // modern browsers: disable IE's buggy auditor
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		return c.Next()
	}
}

func durOr(v, d time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return d
}

func CreateFiber(host, port string, opt ServerOpt) *FiberServer {
	bodyLimit := opt.BodyLimit
	if bodyLimit <= 0 {
		bodyLimit = defaultBodyLimit
	}
	app := fiber.New(fiber.Config{
		ReadTimeout:  durOr(opt.ReadTimeout, defaultReadTimeout),
		WriteTimeout: durOr(opt.WriteTimeout, defaultWriteTimeout),
		IdleTimeout:  durOr(opt.IdleTimeout, defaultIdleTimeout),
		BodyLimit:    bodyLimit,
	})

	app.Use(requestIDMiddleware())
	if !opt.DisableSecurityHeaders {
		app.Use(securityHeaders())
	}

	if len(opt.Origins) == 0 {
		zlog.Warn().Msg("fiber server: no CORS origins configured, allowing any origin without credentials")
		app.Use(cors.New())
	} else {
		wildcard := slices.Contains(opt.Origins, "*")
		app.Use(cors.New(cors.Config{
			AllowOrigins: opt.Origins,
			AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Requested-With", RequestIDHeader},
			AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			// credentials together with "*" is invalid and unsafe
			AllowCredentials: !wildcard,
			ExposeHeaders:    []string{RequestIDHeader},
		}))
	}

	app.Use(recover.New())

	app.Get("/ok", func(c fiber.Ctx) error {
		return c.SendString("OK!")
	})

	app.Get("/version", func(c fiber.Ctx) error {
		buildTimeGmt3 := "unknown"
		if t, err := time.Parse(time.RFC3339, version.BuildTime); err == nil {
			loc := time.FixedZone("GMT+3", 3*60*60)
			buildTimeGmt3 = t.In(loc).Format(time.RFC3339)
		}

		return c.JSON(fiber.Map{
			"version":       version.Version,
			"buildTime":     version.BuildTime,
			"buildTimeGmt3": buildTimeGmt3,
			"commitSha":     version.CommitSHA,
		})
	})

	serv := &FiberServer{
		Engine:     app,
		ServerHost: host,
		ServerPort: port,
	}
	humaRouter := serv.SetupHumaDocs()
	serv.HumaRouter = humaRouter

	return serv
}

func (s *FiberServer) SetupHumaDocs() huma.API {

	s.Engine.Get("/assets", static.New("./public/assets"))
	s.Engine.Use("/static", static.New("", static.Config{
		FS: styles.Embedded, //depricated
		// PathPrefix: "static",
	}))

	// TODO: Customize OpenAPI generation to sort tags

	//huma related path
	config := huma.DefaultConfig("API", version.Version)
	config.DefaultFormat = "application/json"
	config.DocsPath = "/"
	humaRouter := humafiber.NewWithGroup(s.Engine, s.Engine, config)
	s.Engine.Get("/docs", ServFiberDoc)

	return humaRouter

	// s.Engine.StaticFS("/static", http.FS(EmbeddedAssets))
}

// Listen starts the server and panics on failure (legacy behaviour).
// Prefer ListenE.
func (s *FiberServer) Listen() error {
	err := s.ListenE()
	if err != nil {
		zlog.Panic().Err(err).Msg("listen Error")
	}
	return err
}

// ListenE starts the server and returns the error instead of panicking.
func (s *FiberServer) ListenE() error {

	s.Engine.Get("/ping", func(c fiber.Ctx) error {
		return c.SendString("pong!")
	})
	cmn.LogTrace("server started at", fmt.Sprintf("http://127.0.0.1:%s/docs", s.ServerPort))
	return s.Engine.Listen(net.JoinHostPort(s.ServerHost, s.ServerPort))
}

//=======================  Deprecated

func (s *FiberServer) SetupMiddleware() {
	// embeddedAssets, err := fs.Sub(EmbedAsset, "public/static/styles")
	// if err != nil {
	// 	panic(err)
	// }
	// s.Engine.Use(gin.Logger())
	// s.Engine.Use(gin.Recovery())
	// s.Engine.Static("/assets", "./public/assets")
	// s.Engine.Use("/static", filesystem.New(filesystem.Config{
	// 	Root: http.FS(styles.Embedded),
	// 	// Root: http.FS(EmbeddedAssets),
	// 	// PathPrefix: "static",
	// }))
}
