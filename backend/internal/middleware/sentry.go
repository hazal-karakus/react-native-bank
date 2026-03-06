package middleware

import (
	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
)

// SentryContextBridge copies the Sentry Hub that sentrygin stored on the gin
// context onto the request's context.Context.  This lets handlers create child
// spans with sentry.StartSpan(c.Request.Context(), …) without having to touch
// the gin context directly.
func SentryContextBridge() gin.HandlerFunc {
	return func(c *gin.Context) {
		hub := sentrygin.GetHubFromContext(c)
		if hub != nil {
			c.Request = c.Request.WithContext(
				sentry.SetHubOnContext(c.Request.Context(), hub),
			)
		}
		c.Next()
	}
}
