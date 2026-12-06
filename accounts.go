package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"sync"
)

type BudgetService struct {
	repo     Repository
	logger   Logger
	notifier Notifier
	mu       sync.RWMutex
	strategy BalanceStrategy
}

func NewBudgetService(repo Repository, strategy BalanceStrategy, logger Logger, notifier Notifier) *BudgetService {
	return &BudgetService{repo: repo, strategy: strategy, logger: logger, notifier: notifier}
}

func (s *BudgetService) SetStrategy(strategy BalanceStrategy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.strategy = strategy
}

type Session struct {
	service     *BudgetService
	id          ID
	Name, Email string
	Personal    ID
}

func (s *BudgetService) session(user User) *Session {
	return &Session{service: s, id: user.ID, Name: user.Name, Email: user.Email, Personal: user.Personal}
}

func normalizedEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return "", fmt.Errorf("%w: email", ErrInvalid)
	}
	return email, nil
}

func passwordHash(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, 600_000, 32)
}

func (s *BudgetService) Register(name, email, password string) (*Session, error) {
	name = strings.TrimSpace(name)
	email, err := normalizedEmail(email)
	if err != nil {
		return nil, err
	}
	if name == "" || len([]rune(name)) > 100 || len(password) < 8 {
		return nil, fmt.Errorf("%w: требуется имя и пароль от 8 символов", ErrInvalid)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	hash, err := passwordHash(password, salt)
	if err != nil {
		return nil, err
	}

	var user User
	err = s.repo.Update(func(data *ledger) error {
		if _, found := userByEmail(data.Users, email); found {
			return ErrConflict
		}
		user = User{ID: data.nextID(), Personal: data.nextID(), Name: name, Email: email, Salt: salt, PasswordHash: hash}
		data.Users = append(data.Users, user)
		data.Budgets = append(data.Budgets, Budget{
			ID: user.Personal, Owner: user.ID, Name: "Личный бюджет", Members: []ID{user.ID},
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.session(user), nil
}

func userByEmail(users []User, email string) (User, bool) {
	for _, user := range users {
		if user.Email == email {
			return user, true
		}
	}
	return User{}, false
}

func (s *BudgetService) Login(email, password string) (*Session, error) {
	email, err := normalizedEmail(email)
	if err != nil {
		return nil, ErrCredentials
	}
	var user User
	err = s.repo.View(func(data ledger) error {
		var found bool
		user, found = userByEmail(data.Users, email)
		if !found {
			return ErrCredentials
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	hash, err := passwordHash(password, user.Salt)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(hash, user.PasswordHash) != 1 {
		return nil, ErrCredentials
	}
	return s.session(user), nil
}

func (s *Session) budgetIndex(data ledger, id ID) int {
	return slices.IndexFunc(data.Budgets, func(b Budget) bool {
		return b.ID == id && slices.Contains(b.Members, s.id)
	})
}

func (s *Session) CreateSharedBudget(name string) (Budget, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return Budget{}, ErrInvalid
	}
	var budget Budget
	err := s.service.repo.Update(func(data *ledger) error {
		budget = Budget{ID: data.nextID(), Owner: s.id, Name: name, Shared: true, Members: []ID{s.id}}
		data.Budgets = append(data.Budgets, budget)
		return nil
	})
	budget.Members = slices.Clone(budget.Members)
	return budget, err
}

func (s *Session) Invite(budgetID ID, email string) (BudgetInvitation, error) {
	email, err := normalizedEmail(email)
	if err != nil {
		return BudgetInvitation{}, err
	}
	var invitation BudgetInvitation
	err = s.service.repo.Update(func(data *ledger) error {
		i := s.budgetIndex(*data, budgetID)
		if i < 0 || !data.Budgets[i].Shared || data.Budgets[i].Owner != s.id {
			return ErrNotFound
		}
		if user, ok := userByEmail(data.Users, email); ok && slices.Contains(data.Budgets[i].Members, user.ID) {
			return ErrConflict
		}
		for _, inv := range data.Invitations {
			if inv.BudgetID == budgetID && inv.InviteeEmail == email && inv.Status == Pending {
				return ErrConflict
			}
		}
		invitation = BudgetInvitation{ID: data.nextID(), BudgetID: budgetID, InviteeEmail: email, Status: Pending}
		data.Invitations = append(data.Invitations, invitation)
		return nil
	})
	return invitation, err
}

func (s *Session) isRecipient(data ledger, inv BudgetInvitation) bool {
	recipient, found := userByEmail(data.Users, inv.InviteeEmail)
	return found && recipient.ID == s.id
}

func (s *Session) Invitation(id ID) (BudgetInvitation, error) {
	var invitation BudgetInvitation
	err := s.service.repo.View(func(data ledger) error {
		for _, inv := range data.Invitations {
			if inv.ID == id && (s.budgetIndex(data, inv.BudgetID) >= 0 || s.isRecipient(data, inv)) {
				invitation = inv
				return nil
			}
		}
		return ErrNotFound
	})
	return invitation, err
}

func (s *Session) AcceptInvitation(id ID) (BudgetInvitation, error) {
	var invitation BudgetInvitation
	err := s.service.repo.Update(func(data *ledger) error {
		i := slices.IndexFunc(data.Invitations, func(inv BudgetInvitation) bool { return inv.ID == id })
		if i < 0 || !s.isRecipient(*data, data.Invitations[i]) {
			return ErrNotFound
		}
		inv := &data.Invitations[i]
		if inv.Status != Pending {
			return ErrConflict
		}
		j := slices.IndexFunc(data.Budgets, func(b Budget) bool { return b.ID == inv.BudgetID && b.Shared })
		if j < 0 {
			return ErrNotFound
		}
		inv.Status = Accepted
		data.Budgets[j].Members = append(data.Budgets[j].Members, s.id)
		invitation = *inv
		return nil
	})
	return invitation, err
}
