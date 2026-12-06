package main

import (
	"fmt"
	"io"
	"os"
)

func runDemo(out io.Writer) error {
	fmt.Fprintln(out, "MoneyFlow — личный бюджет")
	repo := &MemoryRepository{}
	adapter := ConsoleNotifierAdapter{Sink: ConsoleMessageSink{Out: out}}
	svc := NewBudgetService(repo, AllTimeBalanceStrategy{}, ConsoleLogger{Out: out}, adapter)
	user, err := svc.Register("Марина", "demo@example.test", "Demo-MoneyFlow-2026")
	if err != nil {
		return err
	}
	salary, err := user.AddCategory(user.Personal, "Зарплата", Income, "#2E7D32")
	if err != nil {
		return err
	}
	food, err := user.AddCategory(user.Personal, "Продукты", Expense, "#EF6C00")
	if err != nil {
		return err
	}

	for _, row := range []struct {
		category          Category
		amount            Money
		date, description string
	}{
		{salary, 700000, "2026-10-25", "Доход за октябрь"},
		{salary, 5_000_000, "2026-11-01", "Доход за ноябрь"},
		{food, 90001, "2026-11-15", "Покупки"},
	} {
		draft := NewTransactionBuilder(row.category.ID, row.amount, row.date).WithDescription(row.description)
		if _, err := user.AddTransaction(draft); err != nil {
			return err
		}
	}

	const month = "2026-11"
	balance, err := user.GetBalance(user.Personal, month)
	if err != nil {
		return err
	}
	svc.SetStrategy(MonthlyCashFlowStrategy{})
	cashFlow, err := user.GetBalance(user.Personal, month)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Баланс за всё время: %s руб.\n", balance)
	fmt.Fprintf(out, "Денежный поток за ноябрь: %s руб.\n", cashFlow)

	if _, err := user.SetLimit(food.ID, month, 100000); err != nil {
		return err
	}
	limit, err := user.CheckBudget(food.ID, month)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Потрачено: %s руб. Остаток: %s руб.\n", limit.Spent, limit.Remaining)

	board, err := NewReportFacade(user).Dashboard(user.Personal, month)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Дашборд за ноябрь: доходы %s руб., расходы %s руб.\n", board.Income, board.Expense)

	silent := NewBudgetService(repo, AllTimeBalanceStrategy{}, NullLogger{}, adapter)
	silentUser, err := silent.Login("demo@example.test", "Demo-MoneyFlow-2026")
	if err != nil {
		return err
	}
	draft := NewTransactionBuilder(food.ID, 1, "2026-11-16").WithDescription("Поправка")
	if _, err := silentUser.AddTransaction(draft); err != nil {
		return err
	}
	fmt.Fprintln(out, "Операция на 0.01 руб. сохранена без записи в журнал (NullLogger).")
	return nil
}

func main() {
	if err := runDemo(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
