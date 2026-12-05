// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: the same El Corte Inglés supermarket platform serves Portugal
// (.pt) and Spain (.es). The site is chosen by the configured base URL
// (ELCORTEINGLES_SUPERMERCADO_BASE_URL or config base_url); Portugal is the default.

package cli

import (
	"strings"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/client"
	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/config"
)

// eciSiteFromConfig resolves the site before a client exists (auth login).
func eciSiteFromConfig(configPath string) eciSiteInfo {
	cfg, err := config.Load(configPath)
	if err != nil || cfg == nil {
		return eciSites["pt"]
	}
	return eciSiteFor(cfg.BaseURL)
}

type eciSiteInfo struct {
	Country string // pt | es
	Origin  string // https://www.elcorteingles.pt
	Domain  string // cookie domain, .elcorteingles.pt
	Search  string // search path segment: pesquisar | buscar
	Scope   string // food-firefly list scope
}

var eciSites = map[string]eciSiteInfo{
	"pt": {Country: "pt", Origin: "https://www.elcorteingles.pt", Domain: ".elcorteingles.pt", Search: "pesquisar", Scope: "supermarketPortugal"},
	"es": {Country: "es", Origin: "https://www.elcorteingles.es", Domain: ".elcorteingles.es", Search: "buscar", Scope: "supermarket"},
}

// eciSiteFor maps a base URL to its site; anything not .es is Portugal.
func eciSiteFor(baseURL string) eciSiteInfo {
	host := strings.ToLower(baseURL)
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	host = strings.SplitN(host, "/", 2)[0]
	host = strings.SplitN(host, ":", 2)[0]
	if host == "elcorteingles.es" || strings.HasSuffix(host, ".elcorteingles.es") {
		return eciSites["es"]
	}
	return eciSites["pt"]
}

func eciSiteOf(c *client.Client) eciSiteInfo {
	if c == nil {
		return eciSites["pt"]
	}
	return eciSiteFor(c.BaseURL)
}

// eciScoped swaps the Portuguese list scope in a spec-derived path for the
// active site's scope.
func eciScoped(c *client.Client, path string) string {
	return strings.ReplaceAll(path, eciSites["pt"].Scope, eciSiteOf(c).Scope)
}
