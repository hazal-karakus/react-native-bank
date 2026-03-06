package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	mrand "math/rand"
	"net/http"
	"time"

	"bank-backend/internal/models"
	"bank-backend/internal/store"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AuthHandler struct {
	store *store.MemoryStore
}

func NewAuthHandler(s *store.MemoryStore) *AuthHandler {
	return &AuthHandler{store: s}
}

type sendOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
}

type verifyOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
	OTP   string `json:"otp" binding:"required"`
}

type registerRequest struct {
	FirstName   string `json:"first_name" binding:"required"`
	LastName    string `json:"last_name" binding:"required"`
	DateOfBirth string `json:"date_of_birth" binding:"required"`
	Email       string `json:"email"`
}

// SendOTP accepts a phone number and "sends" a dummy OTP.
func (h *AuthHandler) SendOTP(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "auth.send_otp",
		sentry.WithDescription("Send OTP to phone number"))
	defer span.Finish()

	var req sendOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	span.SetTag("phone.masked", maskPhone(req.Phone))

	const dummyOTP = "123456"
	log.Printf("[DEV] OTP for %s: %s\n", req.Phone, dummyOTP)

	// Simulate DB read: look up existing user record
	lookupSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT * FROM users WHERE phone = ?"))
	lookupSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(40, 90))
	user, exists := h.store.GetUserByPhone(req.Phone)
	lookupSpan.Finish()

	if !exists {
		user = &models.User{
			ID:        uuid.New().String(),
			Phone:     req.Phone,
			CreatedAt: time.Now(),
		}
	}
	user.OTP = dummyOTP
	user.OTPAttempts = 0 // reset so the fail-then-succeed cycle restarts

	// Simulate DB write: persist user with new OTP
	saveSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("INSERT INTO users ..."))
	saveSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(60, 130))
	h.store.SaveUser(user)
	saveSpan.Finish()

	// Simulate SMS gateway roundtrip (network call to provider)
	smsSpan := sentry.StartSpan(span.Context(), "http.client",
		sentry.WithDescription("POST https://sms-gateway.internal/v1/send"))
	smsSpan.SetTag("sms.provider", "TwilioSim")
	smsSpan.SetTag("sms.destination", maskPhone(req.Phone))
	time.Sleep(jitter(250, 480))
	smsSpan.Finish()

	c.JSON(http.StatusOK, gin.H{
		"message": "OTP sent successfully",
		"dev_otp": dummyOTP,
	})
}

// VerifyOTP checks the OTP and returns a session token.
func (h *AuthHandler) VerifyOTP(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "auth.verify_otp",
		sentry.WithDescription("Verify OTP and issue session token"))
	defer span.Finish()

	var req verifyOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	span.SetTag("phone.masked", maskPhone(req.Phone))

	// Simulate DB read: fetch user record
	lookupSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("SELECT * FROM users WHERE phone = ?"))
	lookupSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(40, 90))
	user, exists := h.store.GetUserByPhone(req.Phone)
	lookupSpan.Finish()

	if !exists {
		span.Status = sentry.SpanStatusNotFound
		c.JSON(http.StatusNotFound, gin.H{"error": "phone number not registered"})
		return
	}

	// Simulate cache lookup: validate OTP against Redis
	cacheSpan := sentry.StartSpan(span.Context(), "cache.get",
		sentry.WithDescription("GET otp:{phone} from Redis"))
	cacheSpan.SetTag("cache.backend", "redis")
	cacheSpan.SetTag("cache.hit", "true")
	time.Sleep(jitter(80, 180))
	cacheSpan.Finish()

	// Increment attempt counter and persist before deciding outcome.
	// Attempt 1 always fails (demo story: "first try fails, second succeeds").
	// Sending a new OTP resets the counter back to 0.
	user.OTPAttempts++
	h.store.SaveUser(user)

	if user.OTPAttempts == 1 {
		span.Status = sentry.SpanStatusInternalError

		upstreamErr := fmt.Errorf("OTP verification failed: upstream auth service returned 503")

		// Capture the exception via the request-scoped hub so Sentry links it
		// to the current transaction in the trace view.
		hub := sentry.GetHubFromContext(c.Request.Context())
		hub.WithScope(func(scope *sentry.Scope) {
			scope.SetTag("error.source", "upstream_auth_service")
			scope.SetTag("error.type", "service_unavailable")
			scope.SetContext("upstream_service", map[string]interface{}{
				"name":         "auth-service-v2",
				"status_code":  503,
				"phone_masked": maskPhone(req.Phone),
			})
			hub.CaptureException(upstreamErr)
		})

		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "OTP verification failed, please try again",
		})
		return
	}

	// DEV: accept any code — restore the OTP check in production
	// Simulate token generation: HMAC-SHA256 signing
	tokenSpan := sentry.StartSpan(span.Context(), "token.generate",
		sentry.WithDescription("Sign session token with HMAC-SHA256"))
	time.Sleep(jitter(60, 140))
	token, err := generateToken()
	tokenSpan.Finish()

	if err != nil {
		span.Status = sentry.SpanStatusInternalError
		sentry.CaptureException(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not generate token"})
		return
	}

	user.Token = token
	user.OTP = ""

	// Simulate DB write: persist token
	saveSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("UPDATE users SET token = ? WHERE id = ?"))
	saveSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(60, 130))
	h.store.SaveUser(user)
	saveSpan.Finish()

	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"registered": user.Registered,
		"message":    "OTP verified successfully",
	})
}

// Register completes the user profile after OTP verification.
func (h *AuthHandler) Register(c *gin.Context) {
	span := sentry.StartSpan(c.Request.Context(), "auth.register",
		sentry.WithDescription("Save user profile and create account"))
	defer span.Finish()

	userI, _ := c.Get("user")
	user := userI.(*models.User)

	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	span.SetTag("user.id", user.ID)

	user.FirstName = req.FirstName
	user.LastName = req.LastName
	user.DateOfBirth = req.DateOfBirth
	user.Email = req.Email
	user.Registered = true

	// Simulate DB write: save profile
	saveUserSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("UPDATE users SET first_name = ?, last_name = ?, ... WHERE id = ?"))
	saveUserSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(80, 160))
	h.store.SaveUser(user)
	saveUserSpan.Finish()

	// Simulate KYC identity verification (external compliance service)
	kycSpan := sentry.StartSpan(span.Context(), "http.client",
		sentry.WithDescription("POST https://kyc.internal/v2/identity-check"))
	kycSpan.SetTag("kyc.provider", "IdentityVerifySim")
	kycSpan.SetTag("kyc.result", "pass")
	time.Sleep(jitter(350, 700))
	kycSpan.Finish()

	// Create a checking account with a welcome balance
	account := &models.Account{
		ID:       uuid.New().String(),
		UserID:   user.ID,
		Balance:  1000.00,
		Currency: "USD",
		IBAN:     generateIBAN(),
		Type:     "checking",
	}

	// Simulate core-banking ledger write
	ledgerSpan := sentry.StartSpan(span.Context(), "http.client",
		sentry.WithDescription("POST https://ledger.internal/v1/accounts"))
	ledgerSpan.SetTag("ledger.account_type", account.Type)
	ledgerSpan.SetTag("ledger.currency", account.Currency)
	time.Sleep(jitter(120, 280))
	ledgerSpan.Finish()

	// Simulate DB write: persist account record
	saveAccountSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("INSERT INTO accounts (id, user_id, balance, ...) VALUES (...)"))
	saveAccountSpan.SetTag("db.system", "postgresql")
	time.Sleep(jitter(80, 160))
	h.store.SaveAccount(account)
	saveAccountSpan.Finish()

	// Seed realistic transaction history for the new account
	seedSpan := sentry.StartSpan(span.Context(), "db.query",
		sentry.WithDescription("INSERT INTO transactions ... (bulk seed)"))
	seedSpan.SetTag("db.system", "postgresql")
	now := time.Now()
	seeds := []struct {
		desc     string
		category string
		amount   float64
		txType   string
		daysAgo  int
	}{
		{"Welcome Bonus", "bonus", 1000.00, "credit", 0},
		{"Coffee Shop", "food_and_drink", -4.50, "debit", 0},
		{"Grocery Store", "groceries", -67.20, "debit", 1},
		{"Salary", "income", 3500.00, "credit", 5},
		{"Netflix", "entertainment", -15.99, "debit", 6},
	}
	for _, s := range seeds {
		h.store.SaveTransaction(&models.Transaction{
			ID:          uuid.New().String(),
			AccountID:   account.ID,
			Amount:      s.amount,
			Description: s.desc,
			Category:    s.category,
			Date:        now.AddDate(0, 0, -s.daysAgo),
			Type:        s.txType,
		})
	}
	seedSpan.Finish()

	c.JSON(http.StatusOK, gin.H{
		"message": "Registration successful",
		"user": gin.H{
			"id":            user.ID,
			"phone":         user.Phone,
			"first_name":    user.FirstName,
			"last_name":     user.LastName,
			"date_of_birth": user.DateOfBirth,
			"email":         user.Email,
		},
	})
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func generateIBAN() string {
	r := mrand.New(mrand.NewSource(time.Now().UnixNano()))
	return fmt.Sprintf("GB%02d BANK %04d %04d %04d %02d",
		r.Intn(99)+1,
		r.Intn(9999)+1,
		r.Intn(9999)+1,
		r.Intn(9999)+1,
		r.Intn(99)+1,
	)
}

func maskPhone(phone string) string {
	if len(phone) <= 4 {
		return "****"
	}
	return "****" + phone[len(phone)-4:]
}

// jitter returns a random duration between min and max milliseconds.
func jitter(minMs, maxMs int) time.Duration {
	r := mrand.New(mrand.NewSource(time.Now().UnixNano()))
	ms := minMs + r.Intn(maxMs-minMs+1)
	return time.Duration(ms) * time.Millisecond
}
