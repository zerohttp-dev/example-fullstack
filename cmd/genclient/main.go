// Command genclient regenerates the TypeScript client from the API's OpenAPI
// document. It builds the same API as cmd/api, collects the document it
// serves, and writes a typed client for the SPA.
package main

import (
	"flag"
	"fmt"
	"log"
	"runtime/debug"

	"go.zerohttp.dev/zerohttp/v2/openapi"
	"go.zerohttp.dev/zerohttp/v2/openapi/clientgen"

	"go.zerohttp.dev/example-fullstack/internal/api"
	"go.zerohttp.dev/example-fullstack/internal/config"
)

func main() {
	out := flag.String("out", "web/src/api", "output directory for the generated client")
	check := flag.Bool("check", false, "report differences instead of writing files")
	flag.Parse()

	if err := run(*out, *check); err != nil {
		log.Fatal(err)
	}
}

// run builds the API, collects its OpenAPI document, and generates a client.
func run(out string, check bool) error {
	if version := clientgenVersion(); version != "" {
		clientgen.Version = version
	}

	doc, err := document()
	if err != nil {
		return err
	}

	return clientgen.Generate(doc, clientgen.Options{
		Language: "ts",
		Out:      out,
		Check:    check,
	})
}

// clientgenVersion returns the zerohttp module version compiled into this
// command, so generated headers and lock files name the released generator
// instead of its "devel" default. A local replacement keeps the required
// version; a versioned replacement uses its version.
func clientgenVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, dep := range info.Deps {
		if dep.Path != "go.zerohttp.dev/zerohttp/v2" {
			continue
		}
		if dep.Replace != nil && dep.Replace.Version != "" {
			return dep.Replace.Version
		}
		if dep.Version == "" || dep.Version == "(devel)" {
			return ""
		}
		return dep.Version
	}
	return ""
}

// document returns the OpenAPI document served by an application built from a
// fixed development configuration. Generation must not depend on the
// environment, so the configuration is explicit rather than loaded from files
// and variables.
func document() (*openapi.Document, error) {
	cfg := config.Config{
		BindAddr:              config.DefaultBindAddr,
		JWTSecret:             config.DevelopmentJWTSecret,
		CSRFKey:               config.DevelopmentCSRFKey,
		AccessTokenTTL:        config.DefaultAccessTokenTTL,
		RefreshTokenTTL:       config.DefaultRefreshTokenTTL,
		MaxRequestBodyBytes:   config.DefaultMaxRequestBodyBytes,
		RateLimitPublicRate:   config.DefaultPublicRateLimit,
		RateLimitPublicWindow: config.DefaultRateWindow,
		RateLimitAuthRate:     config.DefaultAuthRateLimit,
		RateLimitAuthWindow:   config.DefaultRateWindow,
	}

	doc, err := api.Document(cfg)
	if err != nil {
		return nil, fmt.Errorf("collect OpenAPI document: %w", err)
	}
	return doc, nil
}
