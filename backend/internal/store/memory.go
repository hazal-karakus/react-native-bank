package store

import (
	"sync"

	"bank-backend/internal/models"
)

type MemoryStore struct {
	mu           sync.RWMutex
	users        map[string]*models.User        // phone -> user
	byToken      map[string]*models.User        // token -> user
	accounts     map[string]*models.Account     // userID -> account
	transactions map[string]*models.Transaction // txID -> transaction
	txByAccount  map[string][]string            // accountID -> []txID (insertion order)
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:        make(map[string]*models.User),
		byToken:      make(map[string]*models.User),
		accounts:     make(map[string]*models.Account),
		transactions: make(map[string]*models.Transaction),
		txByAccount:  make(map[string][]string),
	}
}

func (s *MemoryStore) GetUserByPhone(phone string) (*models.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[phone]
	return u, ok
}

func (s *MemoryStore) GetUserByToken(token string) (*models.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.byToken[token]
	return u, ok
}

func (s *MemoryStore) SaveUser(user *models.User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[user.Phone] = user
	if user.Token != "" {
		s.byToken[user.Token] = user
	}
}

func (s *MemoryStore) GetAccountByUserID(userID string) (*models.Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.accounts[userID]
	return a, ok
}

func (s *MemoryStore) SaveAccount(account *models.Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[account.UserID] = account
}

// ── Transactions ──────────────────────────────────────────────────────────────

func (s *MemoryStore) SaveTransaction(tx *models.Transaction) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transactions[tx.ID] = tx
	s.txByAccount[tx.AccountID] = append(s.txByAccount[tx.AccountID], tx.ID)
}

// GetTransactionByID returns a single transaction by its ID.
// NOTE: No secondary index exists on transactions.id — callers should expect
// full-table-scan performance on large datasets.
func (s *MemoryStore) GetTransactionByID(id string) (*models.Transaction, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tx, ok := s.transactions[id]
	return tx, ok
}

// GetTransactionIDsByAccountID returns the ordered list of transaction IDs for
// an account. Only IDs are returned — callers must fetch each record separately.
func (s *MemoryStore) GetTransactionIDsByAccountID(accountID string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.txByAccount[accountID]
	result := make([]string, len(ids))
	copy(result, ids)
	return result
}
