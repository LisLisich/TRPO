package main

import (
	"errors"
	"testing"
)

type recordingNotifier struct{ messages []string }

func (n *recordingNotifier) Notify(message string) { n.messages = append(n.messages, message) }

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func must[T any](t *testing.T, value T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func checked[T any](t *testing.T) func(T, error) T {
	return func(value T, err error) T {
		t.Helper()
		return must(t, value, err)
	}
}

const testPassword = "MoneyFlow-test-2026"
const november = "2026-11"

func registerTestUser(t *testing.T, svc *BudgetService, email string) *Session {
	t.Helper()
	return checked[*Session](t)(svc.Register("Тестовый пользователь", email, testPassword))
}

func newFixture(t *testing.T) (*BudgetService, *Session, *recordingNotifier) {
	t.Helper()
	notifier := &recordingNotifier{}
	svc := NewBudgetService(&MemoryRepository{}, AllTimeBalanceStrategy{}, NullLogger{}, notifier)
	return svc, registerTestUser(t, svc, "tester@example.test"), notifier
}

func category(t *testing.T, user *Session, budget ID, name string, kind Kind) Category {
	t.Helper()
	return checked[Category](t)(user.AddCategory(budget, name, kind, "#2E7D32"))
}

func operation(t *testing.T, user *Session, cat Category, amount Money, date, description string) Transaction {
	t.Helper()
	draft := NewTransactionBuilder(cat.ID, amount, date).WithDescription(description)
	return checked[Transaction](t)(user.AddTransaction(draft))
}

func TestGetBalance_IncomeAndExpense_ReturnsNetAmount(t *testing.T) {
	svc, user, _ := newFixture(t)
	other := registerTestUser(t, svc, "other@example.test")
	income := category(t, user, user.Personal, "Зарплата", Income)
	expense := category(t, user, user.Personal, "Продукты", Expense)
	operation(t, user, income, 5_700_000, "2026-11-01", "")
	operation(t, user, expense, 1_200_000, "2026-11-12", "")
	operation(t, other, category(t, other, other.Personal, "Доход", Income), 2_000_000, "2026-11-03", "")
	equal(t, checked[Money](t)(user.GetBalance(user.Personal, november)), 4_500_000)
}

func TestBuildWarning_WithMonthlyExpense_ReturnsExpectedText(t *testing.T) {
	_, user, notifier := newFixture(t)
	food := category(t, user, user.Personal, "Продукты", Expense)
	_, err := user.SetLimit(food.ID, november, 100000)
	if err != nil {
		t.Fatal(err)
	}
	operation(t, user, food, 90001, "2026-11-15", "")
	state := checked[LimitStatus](t)(user.CheckBudget(food.ID, november))
	want := "Категория «Продукты»: остаток 99.99 руб. при лимите 1000.00 руб."
	equal(t, state.Warning, want)
	equal(t, len(notifier.messages), 1)
	equal(t, notifier.messages[0], want)
}

func TestTryAddTransaction_ZeroAmount_ReturnsFalse(t *testing.T) {
	_, user, _ := newFixture(t)
	food := category(t, user, user.Personal, "Продукты", Expense)
	equal(t, user.TryAddTransaction(NewTransactionBuilder(food.ID, 0, "2026-11-15")), false)
	equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 0)
}

func TestAddTransaction_NegativeAmount_ReturnsAmountError(t *testing.T) {
	_, user, _ := newFixture(t)
	food := category(t, user, user.Personal, "Продукты", Expense)
	_, err := user.AddTransaction(NewTransactionBuilder(food.ID, -100, "2026-11-15"))
	var amountError *AmountError
	if !errors.As(err, &amountError) {
		t.Fatalf("expected *AmountError, got %v", err)
	}
	equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 0)
	equal(t, amountError.Field, "Amount")
	equal(t, amountError.Error(), "сумма должна быть больше нуля")
}

func TestCheckBudget_RemainingAtThreshold_NotifiesOnlyBelowTenPercent(t *testing.T) {
	for _, test := range []struct {
		name             string
		spend, remaining Money
		notifications    int
	}{
		{"100.01", 89999, 10001, 0},
		{"100.00", 90000, 10000, 0},
		{"99.99", 90001, 9999, 1},
		{"0.00", 100000, 0, 1},
		{"minus_0.01", 100001, -1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, user, notifier := newFixture(t)
			food := category(t, user, user.Personal, "Продукты", Expense)
			checked[MonthlyBudget](t)(user.SetLimit(food.ID, november, 100000))
			operation(t, user, food, test.spend, "2026-11-15", "")
			status := checked[LimitStatus](t)(user.CheckBudget(food.ID, november))
			equal(t, status.Spent, test.spend)
			equal(t, status.Remaining, test.remaining)
			equal(t, len(notifier.messages), test.notifications)
			if test.notifications == 0 {
				equal(t, status.Warning, "")
			} else {
				equal(t, notifier.messages[0], status.Warning)
				if status.Warning == "" {
					t.Fatal("ожидалось предупреждение о лимите")
				}
			}
		})
	}
}
