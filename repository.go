package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

type ledger struct {
	Next         ID
	Users        []User
	Budgets      []Budget
	Categories   []Category
	Transactions []Transaction
	Limits       []MonthlyBudget
	Invitations  []BudgetInvitation
}

func (l *ledger) nextID() ID {
	l.Next++
	return l.Next
}

type Repository interface {
	View(func(ledger) error) error
	Update(func(*ledger) error) error
}

type MemoryRepository struct {
	mu   sync.Mutex
	data ledger
}

func copyLedger(data ledger) ledger {
	data.Users = slices.Clone(data.Users)
	for i := range data.Users {
		data.Users[i].Salt = bytes.Clone(data.Users[i].Salt)
		data.Users[i].PasswordHash = bytes.Clone(data.Users[i].PasswordHash)
	}
	data.Budgets = slices.Clone(data.Budgets)
	for i := range data.Budgets {
		data.Budgets[i].Members = slices.Clone(data.Budgets[i].Members)
	}
	data.Categories = slices.Clone(data.Categories)
	data.Transactions = slices.Clone(data.Transactions)
	data.Limits = slices.Clone(data.Limits)
	data.Invitations = slices.Clone(data.Invitations)
	return data
}

func (r *MemoryRepository) View(read func(ledger) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return read(copyLedger(r.data))
}

func (r *MemoryRepository) Update(change func(*ledger) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	draft := copyLedger(r.data)
	if err := change(&draft); err != nil {
		return err
	}
	r.data = draft
	return nil
}

// JSONRepository обслуживает один экземпляр приложения на файл.
type JSONRepository struct {
	mu   sync.Mutex
	path string
}

func NewJSONRepository(path string) *JSONRepository { return &JSONRepository{path: path} }

func (r *JSONRepository) load() (ledger, error) {
	var data ledger
	contents, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return data, err
	}
	err = json.Unmarshal(contents, &data)
	return data, err
}

func (r *JSONRepository) View(read func(ledger) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, err := r.load()
	if err != nil {
		return err
	}
	return read(data)
}

func (r *JSONRepository) Update(change func(*ledger) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, err := r.load()
	if err != nil {
		return err
	}
	if err := change(&data); err != nil {
		return err
	}

	file, err := os.CreateTemp(filepath.Dir(r.path), ".moneyflow-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encodeErr := json.NewEncoder(file).Encode(data)
	closeErr := file.Close()
	if err := errors.Join(encodeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), r.path)
}

type Logger interface{ Log(string) }
type ConsoleLogger struct{ Out io.Writer }
type NullLogger struct{}

type Notifier interface{ Notify(string) }
type ConsoleMessageSink struct{ Out io.Writer }
type ConsoleNotifierAdapter struct{ Sink ConsoleMessageSink }
