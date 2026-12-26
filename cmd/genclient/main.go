// Command genclient regenerates the TypeScript client from the API's OpenAPI
// document. It builds the same server as cmd/api, fetches the document it
// serves, and writes a typed client for the SPA.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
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

// run builds the API, fetches its OpenAPI document, and generates a client.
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
		Addr:                  config.DefaultAddr,
		JWTSecret:             config.DevelopmentJWTSecret,
		CSRFKey:               config.DevelopmentCSRFKey,
		AccessTokenTTL:        config.DefaultAccessTokenTTL,
		RefreshTokenTTL:       config.DefaultRefreshTokenTTL,
		RateLimitPublicRate:   config.DefaultPublicRateLimit,
		RateLimitPublicWindow: config.DefaultRateWindow,
		RateLimitAuthRate:     config.DefaultAuthRateLimit,
		RateLimitAuthWindow:   config.DefaultRateWindow,
	}

	app, err := api.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("build API: %w", err)
	}

	server := httptest.NewServer(app)
	defer server.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/api/openapi.json", nil)
	if err != nil {
		return nil, fmt.Errorf("build OpenAPI request: %w", err)
	}
	res, err := server.Client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch OpenAPI document: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch OpenAPI document: %s", res.Status)
	}

	var doc openapi.Document
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode OpenAPI document: %w", err)
	}
	return &doc, nil
}
