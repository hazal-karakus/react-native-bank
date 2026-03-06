package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"bank-backend/internal/handlers"
	"bank-backend/internal/middleware"
	"bank-backend/internal/store"

	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
)

func main() {
	// ── Sentry ────────────────────────────────────────────────────────────────
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:              os.Getenv("SENTRY_DSN"),
		EnableTracing:    true,
		TracesSampleRate: 1.0,
		Debug:            true,
		ServerName:       "bank-backend",
	}); err != nil {
		log.Fatalf("sentry.Init: %v", err)
	}
	defer sentry.Flush(2 * time.Second)

	// ── Router ────────────────────────────────────────────────────────────────
	r := gin.Default()

	// CORS — allow all origins in development; include Sentry trace headers
	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, sentry-trace, baggage")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	// Sentry gin middleware — creates a transaction per request and reads
	// incoming sentry-trace / baggage headers for distributed tracing.
	r.Use(sentrygin.New(sentrygin.Options{
		Repanic:         true,
		WaitForDelivery: false,
	}))

	// Bridge Sentry hub onto the request context so handlers can use
	// sentry.StartSpan(c.Request.Context(), …).
	r.Use(middleware.SentryContextBridge())

	// ── Routes ────────────────────────────────────────────────────────────────
	memStore := store.NewMemoryStore()

	authHandler := handlers.NewAuthHandler(memStore)
	accountHandler := handlers.NewAccountHandler(memStore)
	txHandler := handlers.NewTransactionHandler(memStore)

	// Sentry ingest proxy — the frontend DSN is pointed at this server
	// (http://key@10.0.2.2:8080/projectId) so both the native Android transport
	// and the JS transport deliver envelopes here; we forward to real Sentry.
	r.POST("/api/:projectId/envelope/", handlers.SentryIngestProxy)

	// Legacy tunnel endpoint — kept for backward compatibility with any cached
	// bundles that still use tunnel: "http://10.0.2.2:8080/tunnel".
	r.POST("/tunnel", handlers.TunnelSentry)

	api := r.Group("/api/v1")
	{
		auth := api.Group("/auth")
		{
			auth.POST("/send-otp", authHandler.SendOTP)
			auth.POST("/verify-otp", authHandler.VerifyOTP)
			auth.POST("/register", middleware.AuthMiddleware(memStore), authHandler.Register)
		}

		account := api.Group("/account")
		account.Use(middleware.AuthMiddleware(memStore))
		{
			account.GET("/balance", accountHandler.GetBalance)

			// Transaction endpoints — intentional N+1 pattern:
			// GET /transactions returns only IDs; clients fetch each detail separately.
			account.GET("/transactions", txHandler.ListTransactionIDs)
			account.GET("/transactions/:id", txHandler.GetTransactionByID)
		}
	}

	log.Println("Bank API server listening on :8080")
	if err := r.Run(":8080"); err != nil {
		log.Fatal("Failed to start server:", err)
	}
}
