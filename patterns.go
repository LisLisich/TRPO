package main

import (
	"fmt"
	"strings"
)

type BalanceStrategy interface {
	Calculate([]Transaction, string) Money
}

type AllTimeBalanceStrategy struct{}
type MonthlyCashFlowStrategy struct{}

func (AllTimeBalanceStrategy) Calculate(rows []Transaction, _ string) Money {
	income, expense := totals(rows, "")
	return income - expense
}

func (MonthlyCashFlowStrategy) Calculate(rows []Transaction, month string) Money {
	income, expense := totals(rows, month)
	return income - expense
}

func totals(rows []Transaction, month string) (income, expense Money) {
	for _, row := range rows {
		if month != "" && !strings.HasPrefix(row.Date, month+"-") {
			continue
		}
		switch row.Kind {
		case Income:
			income += row.Amount
		case Expense:
			expense += row.Amount
		}
	}
	return income, expense
}

func (l ConsoleLogger) Log(message string) { fmt.Fprintln(l.Out, "[журнал]", message) }
func (NullLogger) Log(string)              {}

func (s ConsoleMessageSink) Deliver(channel, text string) {
	fmt.Fprintf(s.Out, "[%s] %s\n", channel, text)
}

func (a ConsoleNotifierAdapter) Notify(message string) {
	a.Sink.Deliver("уведомление", message)
}

type TransactionBuilder struct{ draft Transaction }

func NewTransactionBuilder(category ID, amount Money, date string) TransactionBuilder {
	return TransactionBuilder{draft: Transaction{CategoryID: category, Amount: amount, Date: date}}
}

func (b TransactionBuilder) WithDescription(description string) TransactionBuilder {
	b.draft.Description = strings.TrimSpace(description)
	return b
}

func (b TransactionBuilder) Build() (Transaction, error) {
	if err := validateAmount(b.draft.Amount); err != nil {
		return Transaction{}, err
	}
	if b.draft.CategoryID <= 0 || !validDate("2006-01-02", b.draft.Date) {
		return Transaction{}, fmt.Errorf("%w: категория или дата операции", ErrInvalid)
	}
	return b.draft, nil
}
