package other

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/thepeacockproject/Octopussy/internal/api/shared"
)

// supportedGameVersion is the GAME_VER our server reports to clients. The game
// sends the client's own version in the request path; this is the version the
// server tells it to run as. It must match the client build or the game
// rejects the config and retries until it gives up ("could not connect").
// 1.3.2 = 007 First Light retail buildid 4407608 (exe FileVersion 1.3.2.0).
const supportedGameVersion = "1.3.2"

// defaultConfigName is the config audience the PC client asks for. Its root
// probe (GET /) carries no config name, and the client only accepts a
// Versions entry whose Name equals "pc-prod" (the string baked into the exe);
// anything else is discarded and the probe is retried until it gives up.
const defaultConfigName = "pc-prod"

// Online config response models. These mirror the JSON the IOI "kconf" config
// discovery service returns. The endpoint tells the game which backend services
// to talk to; since Octopussy is the only server, every URL points at us.

type onlineConfigResponse struct {
	Versions []onlineConfigVersion `json:"Versions"`
}

type onlineConfigVersion struct {
	Name      string                `json:"Name"`
	GameVer   string                `json:"GAME_VER"`
	ServerVer onlineConfigServerVer `json:"SERVER_VER"`
	IssuerId  string                `json:"ISSUER_ID"`
}

type onlineConfigServerVer struct {
	Metrics              onlineConfigMetrics       `json:"Metrics"`
	Authentication       onlineConfigAuth          `json:"Authentication"`
	Configuration        onlineConfigConfiguration `json:"Configuration"`
	Resources            onlineConfigResources     `json:"Resources"`
	GlobalAuthentication onlineConfigGlobalAuth    `json:"GlobalAuthentication"`
}

type onlineConfigMetrics struct {
	MetricsServerHost        string `json:"MetricsServerHost"`
	MetricsServerServicePath string `json:"MetricsServerServicePath"`
	MetricsRouterBaseUrl     string `json:"MetricsRouterBaseUrl"`
	MetricsRouterNamespace   string `json:"MetricsRouterNamespace"`
}

type onlineConfigAuth struct {
	AuthenticationHost                     string `json:"AuthenticationHost"`
	AuthenticationServicePathConfiguration string `json:"AuthenticationServicePathConfiguration"`
	UserChannelServicePath                 string `json:"UserChannelServicePath"`
	PingPath                               string `json:"PingPath"`
}

type onlineConfigConfiguration struct {
	Url          string `json:"Url"`
	AgreementUrl string `json:"AgreementUrl"`
}

type onlineConfigResources struct {
	ResourcesServicePath string `json:"ResourcesServicePath"`
}

type onlineConfigGlobalAuth struct {
	AuthenticationHost string `json:"AuthenticationHost"`
	OAuthPath          string `json:"OAuthPath"`
	RequestedAudience  string `json:"RequestedAudience"`
}

// requestedAudience is the token audience the client should ask for. The PC
// build is the Steam release, so its "pc-prod" config requests the
// "steam-prod_1" audience (matching the gs the client sends at login).
func requestedAudience(configName string) string {
	if configName == "pc-prod" {
		return "steam-prod_1"
	}
	return configName + "_1"
}

// handleOnlineConfig serves the config discovery document. The game hits this
// first to learn where every other service lives; we answer with our own host
// for all of them so the client routes everything back to Octopussy.
func (c *Handler) handleOnlineConfig(w http.ResponseWriter, r *http.Request) {
	configName := r.PathValue("configName")
	if configName == "" {
		configName = defaultConfigName
	}
	version := r.PathValue("version")
	// Echo the client's own requested version back as GAME_VER so the client
	// never rejects the config for a version mismatch; fall back to the
	// supported version when the request carries none (e.g. root probe).
	gameVer := supportedGameVersion
	if version != "" {
		gameVer = strings.ReplaceAll(version, "_", ".")
	}
	issuer := r.URL.Query().Get("issuer")

	base := shared.RequestBaseURL(r)

	resp := onlineConfigResponse{
		Versions: []onlineConfigVersion{{
			Name:     configName,
			GameVer:  gameVer,
			IssuerId: issuer,
			ServerVer: onlineConfigServerVer{
				Metrics: onlineConfigMetrics{
					MetricsServerHost:        base + "/ingest",
					MetricsServerServicePath: "",
					MetricsRouterBaseUrl:     base + "/ingest",
					MetricsRouterNamespace:   "knt",
				},
				Authentication: onlineConfigAuth{
					AuthenticationHost:                     base,
					AuthenticationServicePathConfiguration: "authentication/api/configuration",
					UserChannelServicePath:                 "services",
					PingPath:                               "/ping",
				},
				Configuration: onlineConfigConfiguration{
					Url:          base + "/files/onlineconfig.json",
					AgreementUrl: base + "/files/privacypolicy/knt/privacypolicy.json",
				},
				Resources: onlineConfigResources{
					ResourcesServicePath: base + "/resources-1-0",
				},
				GlobalAuthentication: onlineConfigGlobalAuth{
					AuthenticationHost: base,
					OAuthPath:          "oauth/token",
					RequestedAudience:  requestedAudience(configName),
				},
			},
		}},
	}

	c.Log.Debug("served online config",
		slog.String("config", configName),
		slog.String("version", version),
		slog.String("issuer", issuer),
	)
	c.WriteJSON(w, http.StatusOK, resp)
}
