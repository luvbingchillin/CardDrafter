package main

import (
	"backend/internal/draft"
	"backend/internal/handlers"
	"backend/internal/middleware"
	"backend/internal/telemetry"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func setupRoutes(
	authHandler *handlers.AuthHandler,
	packHandler *handlers.PackHandler,
	analyticsHandler *handlers.AnalyticsHandler,
	draftHandler *draft.DraftHandler,
	healthHandler *handlers.HealthHandler,
) http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /api/packs", handlers.GetPacks)
	router.HandleFunc("POST /api/auth/login", authHandler.Login)
	router.HandleFunc("POST /api/auth/register", authHandler.Register)
	router.HandleFunc("POST /api/auth/logout", authHandler.Logout)
	router.HandleFunc("GET /api/auth/google/callback", authHandler.HandleGoogleCallback)
	router.HandleFunc("GET /api/auth/google", authHandler.HandleGoogleLogin)
	router.Handle("GET /api/auth/me", middleware.AuthMiddleware(http.HandlerFunc(authHandler.GetMe)))
	router.HandleFunc("POST /api/packs/{setCode}/open", packHandler.OpenPack)
	router.HandleFunc("POST /api/packs/{setCode}/simulate", packHandler.SimulatePacks)
	router.HandleFunc("GET /api/packs/{setCode}/analytics", analyticsHandler.GetSetAnalytics)
	router.HandleFunc("GET /api/analytics/leaderboard/luck", analyticsHandler.GetLuckLeaderboard)
	router.Handle("GET /api/draft/{roomId}/ws", middleware.OptionalAuthMiddleware(http.HandlerFunc(draftHandler.ServeWs)))
	router.HandleFunc("GET /healthz", healthHandler.Liveness)
	router.HandleFunc("GET /readyz", healthHandler.Readiness)
	router.Handle("GET /metrics", telemetry.MetricsHandler())

	// Wrap routes with Prometheus latency/counter middleware + OpenTelemetry HTTP tracing
	instrumented := telemetry.HTTPMetricsMiddleware(router)
	return otelhttp.NewHandler(
		instrumented,
		"cardsim-backend",
		otelhttp.WithFilter(func(r *http.Request) bool {
			return r.URL.Path != "/metrics" && r.URL.Path != "/healthz"
		}),
	)
}
