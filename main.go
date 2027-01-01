package main

import (
	"embed"
	"io/fs"
	"log"
	"os"

	"app/internal/cookiejar"
	"go.laravel.com"
	"go.laravel.com/config"
)

//go:embed bootstrap/ssr/renderer.js resources/go-views/*.html
var embedded embed.FS

func main() {
	bundle, err := embedded.ReadFile("bootstrap/ssr/renderer.js")
	if err != nil {
		log.Fatal(err)
	}
	views, err := fs.Sub(embedded, "resources/go-views")
	if err != nil {
		log.Fatal(err)
	}
	base := os.Getenv("APP_BASE_PATH")
	if base == "" {
		base = config.Root()
	}
	options, closeRenderer, err := cookiejar.Options(config.ReadEnv(base), string(bundle), views)
	if err != nil {
		log.Fatal(err)
	}
	defer closeRenderer()
	laravel.Run(options)
}
