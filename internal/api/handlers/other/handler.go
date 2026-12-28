package other

import (
	"net/http"

	"github.com/thepeacockproject/Octopussy/internal/controller"
)

type Handler struct {
	*controller.Controller
}

func NewHandler(controller *controller.Controller) *Handler {
	return &Handler{
		controller,
	}
}

func (c *Handler) RegisterRoutes() {
	mux := c.Mux()

	mux.HandleFunc("POST /oauth/token", c.handleOAuthToken)
	mux.HandleFunc("GET /oauth/token", c.handleOAuthToken)

	// Config discovery: the game's first call, telling it where services live.
	mux.HandleFunc("GET /config/{configName}/{version}", c.handleOnlineConfig)
	// Some clients request the config from the host root, without a path.
	// The steamless client's dev-auth probe also lands here (GET /?grant_type=...),
	// so the root dispatcher answers tokens when a grant_type is present.
	mux.HandleFunc("GET /{$}", c.handleRoot)

	// Static documents the config discovery doc points at.
	mux.HandleFunc("GET /files/onlineconfig.json", c.handleOnlineConfigFile)

	// ServeMux wildcards are whole-segment only, so the handler validates
	// the name itself. A GET pattern also matches HEAD.
	mux.HandleFunc("GET /files/privacypolicy/knt/{file}", c.handlePrivacyPolicy)

	// Resources
	// TODO: Add some sort of wildcard support for the version in the URL
	mux.HandleFunc("GET /resources-1-0/{path...}", c.handleResources)
	mux.HandleFunc("GET /resources-1-1/{path...}", c.handleResources)

	// Metrics ingest: a no-op telemetry sink (config discovery points here).
	mux.HandleFunc("POST /ingest", c.handleMetricsIngest)

	// Authentication configuration: the game's post-login bootstrap call.
	mux.Handle("GET /authentication/api/configuration/Init",
		c.JWT.Middleware(http.HandlerFunc(c.handleAuthConfigInit)))
	mux.Handle("POST /authentication/api/configuration/Init",
		c.JWT.Middleware(http.HandlerFunc(c.handleAuthConfigInit)))
}

// handleRoot answers requests to the host root. The steamless client's
// dev-auth probe is a GET carrying grant_type=steam&dev_userid=...&pId=...
// &buildid=...; real kauth answers that with an empty 200 and IOI's dev
// auth is dead, so we answer it directly with a token JSON. Anything else
// to the root is the config discovery document.
func (c *Handler) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("grant_type") != "" {
		c.handleOAuthToken(w, r)
		return
	}
	c.handleOnlineConfig(w, r)
}
