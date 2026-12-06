package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func persistentFixture(t *testing.T) func() *BudgetService {
	t.Helper()
	path := filepath.Join(t.TempDir(), "moneyflow.json")
	return func() *BudgetService {
		return NewBudgetService(NewJSONRepository(path), AllTimeBalanceStrategy{}, NullLogger{}, &recordingNotifier{})
	}
}

func login(t *testing.T, svc *BudgetService, email string) *Session {
	t.Helper()
	return checked[*Session](t)(svc.Login(email, testPassword))
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestTC_MF_01(t *testing.T) {
	open := persistentFixture(t)
	svc := open()
	other := registerTestUser(t, svc, "fixture13@example.test")
	income := category(t, other, other.Personal, "Зарплата", Income)
	operation(t, other, income, 77700, "2026-11-01", "ЧУЖИЕ ДАННЫЕ TC01")

	checked[*Session](t)(svc.Register("Марина Тестовая", "reg13@example.test", testPassword))
	_, err := svc.Register("Дубликат", "REG13@example.test", testPassword)
	equal(t, errors.Is(err, ErrConflict), true)
	svc = open()
	_, err = svc.Login("reg13@example.test", "wrong-password")
	equal(t, errors.Is(err, ErrCredentials), true)
	user := login(t, svc, "reg13@example.test")
	equal(t, user.Name, "Марина Тестовая")
	equal(t, user.Email, "reg13@example.test")
	equal(t, checked[Money](t)(user.GetBalance(user.Personal, november)), 0)
	equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 0)
	other = login(t, svc, other.Email)
	equal(t, checked[Money](t)(other.GetBalance(other.Personal, november)), 77700)
}

func TestTC_MF_02(t *testing.T) {
	svc, owner, _ := newFixture(t)
	outsider := registerTestUser(t, svc, "outsider13@example.test")
	income := category(t, owner, owner.Personal, "Доход", Income)
	tx := operation(t, owner, income, 5_000_000, "2026-11-01", "PRIVATE_A_TC02")
	equal(t, checked[Transaction](t)(owner.Transaction(tx.ID)), tx)
	_, err := outsider.Transaction(tx.ID)
	equal(t, errors.Is(err, ErrNotFound), true)
	equal(t, errors.Is(outsider.DeleteTransaction(tx.ID), ErrNotFound), true)
	equal(t, len(checked[[]Transaction](t)(outsider.Transactions(outsider.Personal, Filter{}))), 0)
	equal(t, checked[Money](t)(outsider.GetBalance(outsider.Personal, november)), 0)
	equal(t, checked[Transaction](t)(owner.Transaction(tx.ID)), tx)
}

func TestTC_MF_03(t *testing.T) {
	open := persistentFixture(t)
	user := registerTestUser(t, open(), "cat13@example.test")
	salary := checked[Category](t)(user.AddCategory(user.Personal, "Зарплата TC03", Income, "#2E7D32"))
	food := checked[Category](t)(user.AddCategory(user.Personal, "Продукты TC03", Expense, "#EF6C00"))
	equal(t, len(checked[[]Category](t)(user.Categories(user.Personal))), 2)
	updated := checked[Category](t)(user.UpdateCategory(food.ID, "Покупки TC03", Expense, "#1565C0"))
	user = login(t, open(), user.Email)
	cats := checked[[]Category](t)(user.Categories(user.Personal))
	equal(t, len(cats), 2)
	equal(t, cats[0], salary)
	equal(t, cats[1], updated)
	equal(t, cats[1].Name, "Покупки TC03")
	equal(t, cats[1].Color, "#1565C0")
	equal(t, cats[1].Kind, Expense)
	requireNoError(t, user.DeleteCategory(salary.ID))
	requireNoError(t, user.DeleteCategory(food.ID))
	user = login(t, open(), user.Email)
	equal(t, len(checked[[]Category](t)(user.Categories(user.Personal))), 0)
	equal(t, checked[Money](t)(user.GetBalance(user.Personal, november)), 0)
}

func TestTC_MF_04(t *testing.T) {
	open := persistentFixture(t)
	user := registerTestUser(t, open(), "txn13@example.test")
	income := category(t, user, user.Personal, "Зарплата TC04", Income)
	food := category(t, user, user.Personal, "Продукты TC04", Expense)
	balance := func() Money { return checked[Money](t)(user.GetBalance(user.Personal, november)) }
	salary := operation(t, user, income, 5_000_000, "2026-11-01", "Доход TC04")
	equal(t, balance(), 5_000_000)
	tx := operation(t, user, food, 120050, "2026-11-15", "Чек TC04")
	equal(t, balance(), 4_879_950)
	draft := NewTransactionBuilder(food.ID, 150050, "2026-11-16").WithDescription("Исправленный чек TC04")
	checked[Transaction](t)(user.UpdateTransaction(tx.ID, draft))
	user = login(t, open(), user.Email)
	row := checked[Transaction](t)(user.Transaction(tx.ID))
	equal(t, row.Amount, 150050)
	equal(t, row.Date, "2026-11-16")
	equal(t, row.Description, "Исправленный чек TC04")
	equal(t, row.Kind, Expense)
	equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 2)
	equal(t, balance(), 4_849_950)
	requireNoError(t, user.DeleteTransaction(tx.ID))
	equal(t, balance(), 5_000_000)
	requireNoError(t, user.DeleteTransaction(salary.ID))
	equal(t, balance(), 0)
	equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 0)
}

func TestTC_MF_05(t *testing.T) {
	_, user, _ := newFixture(t)
	income := category(t, user, user.Personal, "Зарплата", Income)
	food := category(t, user, user.Personal, "Продукты TC05", Expense)
	operation(t, user, income, 100000, "2026-11-01", "")
	balance := func() Money { return checked[Money](t)(user.GetBalance(user.Personal, november)) }
	rows := func() int { return len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))) }
	draft := NewTransactionBuilder(food.ID, 0, "2026-11-15").WithDescription("Проверка восстановления TC05")
	_, err := user.AddTransaction(draft)
	var amountError *AmountError
	equal(t, errors.As(err, &amountError), true)
	equal(t, rows(), 1)
	equal(t, balance(), 100000)
	tx := operation(t, user, food, 1, "2026-11-15", "Проверка восстановления TC05")
	equal(t, rows(), 2)
	equal(t, balance(), 99999)
	requireNoError(t, user.DeleteTransaction(tx.ID))
	equal(t, rows(), 1)
	equal(t, balance(), 100000)
}

func TestTC_MF_06(t *testing.T) {
	open := persistentFixture(t)
	user := registerTestUser(t, open(), "limit13@example.test")
	income := category(t, user, user.Personal, "Зарплата TC06", Income)
	food := category(t, user, user.Personal, "Продукты TC06", Expense)
	travel := category(t, user, user.Personal, "Транспорт TC06", Expense)
	operation(t, user, income, 2_000_000, "2026-11-01", "")
	operation(t, user, food, 250000, "2026-11-05", "")
	operation(t, user, food, 300000, "2026-11-10", "")
	operation(t, user, food, 900000, "2026-10-31", "")
	operation(t, user, travel, 50000, "2026-11-11", "")
	operation(t, user, travel, 10000, "2026-10-20", "")
	checked[MonthlyBudget](t)(user.SetLimit(food.ID, november, 1_500_000))
	user = login(t, open(), user.Email)
	status := checked[LimitStatus](t)(user.CheckBudget(food.ID, november))
	equal(t, status.Amount, 1_500_000)
	equal(t, status.Spent, 550000)
	equal(t, status.Remaining, 950000)
	equal(t, status.Warning, "")
}

func TestTC_MF_07(t *testing.T) {
	_, user, notifier := newFixture(t)
	food := category(t, user, user.Personal, "Продукты TC07", Expense)
	checked[MonthlyBudget](t)(user.SetLimit(food.ID, november, 1_500_000))
	tx := operation(t, user, food, 1_349_999, "2026-11-15", "Граница TC07")
	check := func(remaining Money, notified bool) {
		t.Helper()
		before := len(notifier.messages)
		status := checked[LimitStatus](t)(user.CheckBudget(food.ID, november))
		equal(t, status.Remaining, remaining)
		equal(t, status.Warning != "", notified)
		equal(t, len(notifier.messages) > before, notified)
	}
	check(150001, false)
	for _, amount := range []Money{1_350_000, 1_350_001} {
		draft := NewTransactionBuilder(food.ID, amount, tx.Date).WithDescription(tx.Description)
		checked[Transaction](t)(user.UpdateTransaction(tx.ID, draft))
		check(1_500_000-amount, amount == 1_350_001)
	}
	requireNoError(t, user.DeleteTransaction(tx.ID))
	check(1_500_000, false)
}

func TestTC_MF_08(t *testing.T) {
	svc, user, _ := newFixture(t)
	salary := category(t, user, user.Personal, "Зарплата", Income)
	freelance := category(t, user, user.Personal, "Фриланс", Income)
	food := category(t, user, user.Personal, "Продукты", Expense)
	home := category(t, user, user.Personal, "Жильё", Expense)
	travel := category(t, user, user.Personal, "Транспорт", Expense)
	entertainment := category(t, user, user.Personal, "Развлечения", Expense)
	operation(t, user, salary, 1_000_000, "2026-10-01", "")
	operation(t, user, entertainment, 100000, "2026-10-20", "")
	operation(t, user, salary, 5_000_000, "2026-11-01", "")
	operation(t, user, freelance, 500000, "2026-11-15", "")
	operation(t, user, food, 800000, "2026-11-03", "")
	operation(t, user, food, 200000, "2026-11-21", "")
	operation(t, user, home, 1_200_000, "2026-11-05", "")
	operation(t, user, travel, 300000, "2026-11-12", "")
	operation(t, user, entertainment, 50000, "2026-11-22", "")
	svc.SetStrategy(MonthlyCashFlowStrategy{})
	equal(t, checked[Money](t)(user.GetBalance(user.Personal, november)), 2_950_000)
	report := checked[Dashboard](t)(NewReportFacade(user).Dashboard(user.Personal, november))
	equal(t, report.Balance, 3_850_000)
	equal(t, report.Income, 5_500_000)
	equal(t, report.Expense, 2_550_000)
	equal(t, len(report.TopExpenses), 3)
	equal(t, report.TopExpenses[0], CategoryTotal{"Жильё", 1_200_000})
	equal(t, report.TopExpenses[1], CategoryTotal{"Продукты", 1_000_000})
	equal(t, report.TopExpenses[2], CategoryTotal{"Транспорт", 300000})
}

func TestTC_MF_09(t *testing.T) {
	_, user, _ := newFixture(t)
	salary := category(t, user, user.Personal, "Зарплата TC09", Income)
	food := category(t, user, user.Personal, "Продукты TC09", Expense)
	travel := category(t, user, user.Personal, "Транспорт TC09", Expense)
	for _, row := range []struct {
		date   string
		amount Money
	}{
		{"2026-09-30", 90000}, {"2026-10-01", 100000}, {"2026-10-15", 25050},
		{"2026-10-20", 74950}, {"2026-10-25", 10000}, {"2026-11-01", 100000},
	} {
		operation(t, user, food, row.amount, row.date, "")
	}
	operation(t, user, salary, 500000, "2026-10-15", "")
	operation(t, user, travel, 30000, "2026-10-10", "")
	facade := NewReportFacade(user)
	report := func(month string, filter Filter) MonthlyReport {
		return checked[MonthlyReport](t)(facade.MonthlyReport(user.Personal, month, filter))
	}
	full := report("2026-10", Filter{})
	equal(t, full.Income, 500000)
	equal(t, full.Expense, 240000)
	equal(t, len(full.Transactions), 6)
	incoming := report("2026-10", Filter{Kind: Income})
	equal(t, len(incoming.Transactions), 1)
	equal(t, incoming.Transactions[0].CategoryID, salary.ID)
	filtered := report("2026-10", Filter{CategoryID: food.ID, From: "2026-10-01", To: "2026-10-20", Kind: Expense})
	equal(t, len(filtered.Transactions), 3)
	equal(t, filtered.Expense, 200000)
	for i, date := range []string{"2026-10-01", "2026-10-15", "2026-10-20"} {
		equal(t, filtered.Transactions[i].Date, date)
	}
	equal(t, len(report("2026-10", Filter{}).Transactions), 6)
	sept := report("2026-09", Filter{})
	equal(t, sept.Income, 0)
	equal(t, sept.Expense, 90000)
	equal(t, len(sept.Transactions), 1)
}

func TestTC_MF_10(t *testing.T) {
	open := persistentFixture(t)
	svc := open()
	a := registerTestUser(t, svc, "family-a13@example.test")
	b := registerTestUser(t, svc, "family-b13@example.test")
	operation(t, a, category(t, a, a.Personal, "Зарплата A", Income), 5_000_000, "2026-11-01", "ЛИЧНОЕ A TC10")
	operation(t, b, category(t, b, b.Personal, "Зарплата B", Income), 1_200_000, "2026-11-01", "ЛИЧНОЕ B TC10")
	group := checked[Budget](t)(a.CreateSharedBudget("Семья TC10"))
	invite := checked[BudgetInvitation](t)(a.Invite(group.ID, b.Email))
	equal(t, invite.Status, Pending)
	_, err := b.Transactions(group.ID, Filter{})
	equal(t, errors.Is(err, ErrNotFound), true)
	_, err = a.AcceptInvitation(invite.ID)
	equal(t, errors.Is(err, ErrNotFound), true)

	svc = open()
	a, b = login(t, svc, a.Email), login(t, svc, b.Email)
	stored := checked[BudgetInvitation](t)(a.Invitation(invite.ID))
	equal(t, stored.Status, Pending)
	equal(t, stored.InviteeEmail, b.Email)
	equal(t, checked[BudgetInvitation](t)(b.AcceptInvitation(invite.ID)).Status, Accepted)
	food := category(t, b, group.ID, "Покупки семьи TC10", Expense)
	tx := operation(t, b, food, 120000, "2026-11-20", "Общий чек TC10")

	svc = open()
	a, b = login(t, svc, a.Email), login(t, svc, b.Email)
	for _, user := range []*Session{a, b} {
		groupRows := checked[[]Transaction](t)(user.Transactions(group.ID, Filter{}))
		equal(t, len(groupRows), 1)
		equal(t, groupRows[0], tx)
		equal(t, checked[BudgetInvitation](t)(user.Invitation(invite.ID)).Status, Accepted)
		equal(t, len(checked[[]Transaction](t)(user.Transactions(user.Personal, Filter{}))), 1)
	}
	equal(t, checked[Money](t)(a.GetBalance(a.Personal, november)), 5_000_000)
	equal(t, checked[Money](t)(b.GetBalance(b.Personal, november)), 1_200_000)
}
