package handlers

import (
	"fmt"
	"net/http"
	"time"

	"bank-backend/internal/models"
	"bank-backend/internal/store"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
)

type TransactionHandler struct {
	store *store.MemoryStore
}

func NewTransactionHandler(s *store.MemoryStore) *TransactionHandler {
	return &TransactionHandler{store: s}
}

// ListTransactionIDs returns ONLY the transaction IDs for the authenticated
// user's account. Clients are expected to call GET /transactions/:id for each
// one to retrieve full details — this is the intentional N+1 pattern.
func (h *TransactionHandler) ListTransactionIDs(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "transaction.list_ids",
		sentry.WithDescription("List transaction IDs for account (IDs only)"))
	defer span.Finish()

	userI, _ := c.Get("user")
	user := userI.(*models.User)
	span.SetTag("user.id", user.ID)

	// Simulate DB read: resolve account for user
	acctSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT id FROM accounts WHERE user_id = ?"))
	acctSpan.SetTag("db.system", "postgresql")
	acctSpan.SetTag("db.operation", "SELECT")
	time.Sleep(jitter(40, 80))
	account, exists := h.store.GetAccountByUserID(user.ID)
	acctSpan.Finish()

	if !exists {
		span.Status = sentry.SpanStatusNotFound
		c.JSON(http.StatusNotFound, gin.H{"error": "account not found"})
		return
	}

	// Simulate DB read: fetch only IDs (no JOIN, no detail columns)
	listSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT id FROM transactions WHERE account_id = ? ORDER BY date DESC"))
	listSpan.SetTag("db.system", "postgresql")
	listSpan.SetTag("db.operation", "SELECT")
	time.Sleep(jitter(50, 110))
	ids := h.store.GetTransactionIDsByAccountID(account.ID)
	listSpan.Finish()

	span.SetTag("transaction.count", fmt.Sprintf("%d", len(ids)))

	// Return only IDs — callers must fetch each detail individually
	result := make([]gin.H, len(ids))
	for i, id := range ids {
		result[i] = gin.H{"id": id}
	}
	c.JSON(http.StatusOK, gin.H{"transaction_ids": result})
}

// GetTransactionByID returns full details for a single transaction.
//
// PERFORMANCE ISSUE: The transactions table has no index on the `id` column.
// Every lookup triggers a full sequential scan across all rows.
// Fix: CREATE INDEX idx_transactions_id ON transactions(id);
func (h *TransactionHandler) GetTransactionByID(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "transaction.get_by_id",
		sentry.WithDescription("Fetch full transaction details by ID"))
	defer span.Finish()

	txID := c.Param("id")
	span.SetTag("transaction.id", txID)

	// SLOW QUERY: no index on transactions.id → full sequential scan
	querySpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT * FROM transactions WHERE id = $1"))
	querySpan.SetTag("db.system", "postgresql")
	querySpan.SetTag("db.operation", "SELECT")
	querySpan.SetTag("db.plan", "Seq Scan on transactions")
	querySpan.SetTag("db.rows_examined", "50000")
	querySpan.SetTag("db.slow_query", "true")
	time.Sleep(jitter(300, 600)) // slow — missing index forces full table scan
	tx, exists := h.store.GetTransactionByID(txID)
	querySpan.Finish()

	if !exists {
		span.Status = sentry.SpanStatusNotFound
		c.JSON(http.StatusNotFound, gin.H{"error": "transaction not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"transaction": gin.H{
			"id":          tx.ID,
			"account_id":  tx.AccountID,
			"amount":      tx.Amount,
			"description": tx.Description,
			"category":    tx.Category,
			"date":        tx.Date.Format("2006-01-02"),
			"type":        tx.Type,
		},
	})
}
