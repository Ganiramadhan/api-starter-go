// Package main is the entrypoint for the Starter Go API server.
//
// @title           Starter Go API
// @version         1.0
// @description     Modular Go API starter built with Fiber, GORM, JWT, and S3-compatible object storage.
// @termsOfService  http://swagger.io/terms/
// @contact.name    API Support
// @BasePath        /
// @schemes         http https
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
// @description     In Swagger UI, paste the token from login; Bearer is added automatically. For curl, use Authorization: Bearer {token}.
package main

import (
	"log"

	"github.com/ganiramadhan/starter-go/internal/app"
	"github.com/ganiramadhan/starter-go/internal/config"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	cfg := config.Load()

	log.Printf("app: starting starter-go (version=%s, env=%s)", version, cfg.App.Env)

	a, err := app.New(cfg)
	if err != nil {
		log.Fatalf("app: bootstrap failed: %v", err)
	}
	if err := a.Run(); err != nil {
		log.Fatalf("app: %v", err)
	}
}
