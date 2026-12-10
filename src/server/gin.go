package server

import (
	"fmt"
	"net"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humagin"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	zlog "github.com/rs/zerolog/log"

	"github.com/birukbelay/gocmn/src/httpx"
	cmn "github.com/birukbelay/gocmn/src/logger"
)

type GinServer struct {
	Engine     *gin.Engine
	HumaRouter huma.API
	ServerHost string
	ServerPort string
}

func Create(host, port string) *GinServer {
	router := gin.Default()
	//router.Use(CORSMiddleware())
	origins := []string{"*"}
	router.Use(cors.New(cors.Config{
		AllowOrigins:  origins,
		AllowMethods:  []string{"PATCH", "GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:  []string{"Origin", "Content-Type", "Authorization", "Content-Length"},
		ExposeHeaders: []string{"Content-Length"},
		// credentials together with "*" is invalid; only enable for explicit origins
		AllowCredentials: !slices.Contains(origins, "*"),
		//AllowOriginFunc: func(origin string) bool {
		//	return origin == "http://localhost:3000"
		//},
		//MaxAge: 12 * time.Hour,
	}))
	// gin mode is left to the GIN_MODE env var / the caller
	router.GET("/", func(c *gin.Context) {
		c.String(200, "holla")
	})
	serv := &GinServer{
		Engine:     router,
		ServerHost: host,
		ServerPort: port,
	}
	config := huma.DefaultConfig("", "")
	config.DefaultFormat = "application/json"
	config.DocsPath = ""

	httpx.Configure(&config)
	humaRouter := humagin.New(router, config)
	humaRouter.UseMiddleware(httpx.Correlate())
	router.GET("/docs", ServGinDoc)
	//huma.AutoRegister(humaRouter, As{})

	serv.SetupMiddleware()
	serv.HumaRouter = humaRouter

	// SetGinRoutes(humaRouter, &dbs)

	return serv
}

func (s *GinServer) SetupMiddleware() {
	s.Engine.Use(gin.Logger())
	s.Engine.Use(gin.Recovery())
	s.Engine.Static("/assets", "./public/assets")
	// s.Engine.StaticFS("/static", http.FS(EmbeddedAssets))
}

// ListenE starts the server and returns the error instead of panicking.
func (s *GinServer) ListenE() error {
	s.Engine.GET("/ping", func(c *gin.Context) {
		c.String(200, "pong")
	})
	cmn.LogTrace("server started at", fmt.Sprintf("http://127.0.0.1:%s/docs", s.ServerPort))
	return s.Engine.Run(net.JoinHostPort(s.ServerHost, s.ServerPort))
}

// Listen starts the server and panics on failure (legacy behaviour).
// Prefer ListenE.
func (s *GinServer) Listen() error {
	err := s.ListenE()
	if err != nil {
		zlog.Panic().Err(err).Msg("listen Error")
	}
	return err
}
