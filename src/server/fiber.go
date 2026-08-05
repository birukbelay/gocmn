package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humafiber"
	"github.com/gofiber/fiber/v2/middleware/cors"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	"github.com/gofiber/fiber/v2/middleware/recover"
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
	Origins string
}

func CreateFiber(host, port string, opt ServerOpt) *FiberServer {

	app := fiber.New()

	if opt.Origins == "" {
		app.Use(cors.New())
	} else {
		app.Use(cors.New(cors.Config{
			AllowOrigins:     opt.Origins,
			AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-Requested-With",
			AllowMethods:     strings.Join([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, ","),
			AllowCredentials: true,
		}))

	}
	// ── Security headers middleware ──
	// app.Use(func(c *fiber.Ctx) error {
	// 	c.Set("X-Content-Type-Options", "nosniff")
	// 	c.Set("X-Frame-Options", "DENY")
	// 	c.Set("X-XSS-Protection", "0") // modern browsers — disable IE's buggy auditor
	// 	c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	// 	c.Set("Cache-Control", "no-store")
	// 	return c.Next()
	// })

	app.Use(recover.New())

	app.Get("/ok", func(c *fiber.Ctx) error {
		return c.SendString("OK!")
	})

	app.Get("/version", func(c *fiber.Ctx) error {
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
			"origin":        opt.Origins,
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

	s.Engine.Static("/assets", "./public/assets")
	s.Engine.Use("/static", filesystem.New(filesystem.Config{
		Root: http.FS(EmbeddedAssets), //depricated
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

func (s *FiberServer) Listen() error {

	s.Engine.Get("/ping", func(c *fiber.Ctx) error {
		return c.SendString("Hello, World!")
	})
	cmn.LogTrace("server started at", fmt.Sprintf("http://127.0.0.1:%s/docs", s.ServerPort))
	err := s.Engine.Listen(s.ServerHost + ":" + s.ServerPort)

	if err != nil {
		zlog.Panic().Err(err).Msg("listen Error")
	}
	return err
}

//=======================  Deprecated

func (s *FiberServer) SetupMiddleware() {
	// embeddedAssets, err := fs.Sub(EmbedAsset, "public/static/styles")
	// if err != nil {
	// 	panic(err)
	// }
	// s.Engine.Use(gin.Logger())
	// s.Engine.Use(gin.Recovery())
	s.Engine.Static("/assets", "./public/assets")
	s.Engine.Use("/static", filesystem.New(filesystem.Config{
		Root: http.FS(styles.Embedded),
		// Root: http.FS(EmbeddedAssets),
		// PathPrefix: "static",
	}))
}
