package main

import (
	"errors"
	"fmt"
	"time"
)

type ID int64
type Money int64 // Сумма в копейках.

const maxAmount Money = 99_999_999_999_999

func (m Money) String() string {
	if m < 0 {
		return fmt.Sprintf("-%d.%02d", -(m / 100), -(m % 100))
	}
	return fmt.Sprintf("%d.%02d", m/100, m%100)
}

type Kind string

const (
	Income  Kind = "income"
	Expense Kind = "expense"
)

type InvitationStatus string

const (
	Pending  InvitationStatus = "pending"
	Accepted InvitationStatus = "accepted"
)

var (
	ErrNotFound    = errors.New("запись недоступна или не найдена")
	ErrConflict    = errors.New("запись уже существует или используется")
	ErrCredentials = errors.New("неверный email или пароль")
	ErrInvalid     = errors.New("недопустимые данные")
)

type AmountError struct {
	Field  string
	Amount Money
}

func (e *AmountError) Error() string {
	if e.Amount <= 0 {
		return "сумма должна быть больше нуля"
	}
	return "сумма выходит за допустимый диапазон"
}

func validateAmount(amount Money) error {
	if amount <= 0 || amount > maxAmount {
		return &AmountError{Field: "Amount", Amount: amount}
	}
	return nil
}

func validDate(layout, value string) bool {
	date, err := time.Parse(layout, value)
	return err == nil && date.Year() > 0 && date.Format(layout) == value
}

type User struct {
	ID                 ID
	Name, Email        string
	Personal           ID
	Salt, PasswordHash []byte
}

type Budget struct {
	ID, Owner ID
	Name      string
	Shared    bool
	Members   []ID
}

type Category struct {
	ID, BudgetID, CreatorID ID
	Name                    string
	Kind                    Kind
	Color                   string
}

type Transaction struct {
	ID, AuthorID, CategoryID ID
	Amount                   Money
	Date, Description        string
	Kind                     Kind
}

type MonthlyBudget struct {
	CategoryID ID
	Month      string
	Amount     Money
}

type BudgetInvitation struct {
	ID, BudgetID ID
	InviteeEmail string
	Status       InvitationStatus
}

type Filter struct {
	CategoryID ID
	Kind       Kind
	From, To   string
}

type LimitStatus struct {
	MonthlyBudget
	Spent, Remaining Money
	Warning          string
}
