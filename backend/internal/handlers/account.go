package handlers

import (
	"net/http"
	"time"

	"bank-backend/internal/models"
	"bank-backend/internal/store"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
)

type AccountHandler struct {
	store *store.MemoryStore
}

func NewAccountHandler(s *store.MemoryStore) *AccountHandler {
	return &AccountHandler{store: s}
}

// GetBalance returns the authenticated user's account balance and details.
func (h *AccountHandler) GetBalance(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "account.get_balance",
		sentry.WithDescription("Fetch user account balance"))
	defer span.Finish()

	userI, _ := c.Get("user")
	user := userI.(*models.User)

	span.SetTag("user.id", user.ID)

	// Simulate DB read: fetch account record
	lookupSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT * FROM accounts WHERE user_id = ?"))
	time.Sleep(jitter(40, 90))
	account, exists := h.store.GetAccountByUserID(user.ID)
	lookupSpan.Finish()

	if !exists {
		span.Status = sentry.SpanStatusNotFound
		c.JSON(http.StatusNotFound, gin.H{"error": "no account found for this user"})
		return
	}

	span.SetTag("account.currency", account.Currency)

	// Simulate fraud / risk assessment engine
	riskSpan := sentry.StartSpan(span.Context(), "http.client",
		sentry.WithDescription("GET https://risk.internal/v1/assess?user_id=..."))
	riskSpan.SetTag("risk.engine", "FraudGuardSim")
	riskSpan.SetTag("risk.score", "12")
	riskSpan.SetTag("risk.verdict", "allow")
	time.Sleep(jitter(150, 320))
	riskSpan.Finish()

	// Simulate FX rate fetch for balance display
	fxSpan := sentry.StartSpan(span.Context(), "http.client",
		sentry.WithDescription("GET https://fx.internal/v1/rates?base=USD"))
	fxSpan.SetTag("fx.base_currency", account.Currency)
	fxSpan.SetTag("fx.source", "ECBSim")
	time.Sleep(jitter(80, 200))
	fxSpan.Finish()

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"first_name": user.FirstName,
			"last_name":  user.LastName,
			"phone":      user.Phone,
		},
		"account": gin.H{
			"id":       account.ID,
			"balance":  account.Balance,
			"currency": account.Currency,
			"iban":     account.IBAN,
			"type":     account.Type,
		},
	})
}
