package main

import (
	"cmp"
	"slices"
)

type MonthlyReport struct {
	Income, Expense Money
	Transactions    []Transaction
}

type CategoryTotal struct {
	Name   string
	Amount Money
}

type Dashboard struct {
	Balance, Income, Expense Money
	TopExpenses              []CategoryTotal
}

type ReportFacade struct{ session *Session }

func NewReportFacade(session *Session) ReportFacade { return ReportFacade{session: session} }

func (f ReportFacade) MonthlyReport(budgetID ID, month string, filter Filter) (MonthlyReport, error) {
	if !validDate("2006-01", month) || !filter.valid() {
		return MonthlyReport{}, ErrInvalid
	}
	var report MonthlyReport
	err := f.session.service.repo.View(func(data ledger) error {
		if f.session.budgetIndex(data, budgetID) < 0 {
			return ErrNotFound
		}
		report.Transactions = transactions(data, budgetID, month, filter)
		report.Income, report.Expense = totals(report.Transactions, "")
		return nil
	})
	return report, err
}

func (f ReportFacade) Dashboard(budgetID ID, month string) (Dashboard, error) {
	if !validDate("2006-01", month) {
		return Dashboard{}, ErrInvalid
	}
	var result Dashboard
	err := f.session.service.repo.View(func(data ledger) error {
		if f.session.budgetIndex(data, budgetID) < 0 {
			return ErrNotFound
		}
		all := transactions(data, budgetID, "", Filter{})
		result.Balance = (AllTimeBalanceStrategy{}).Calculate(all, month)

		rows := transactions(data, budgetID, month, Filter{})
		result.Income, result.Expense = totals(rows, "")
		spending := make(map[ID]Money)
		for _, row := range rows {
			if row.Kind == Expense {
				spending[row.CategoryID] += row.Amount
			}
		}
		for _, category := range data.Categories {
			if amount, ok := spending[category.ID]; ok {
				result.TopExpenses = append(result.TopExpenses, CategoryTotal{category.Name, amount})
			}
		}
		slices.SortFunc(result.TopExpenses, func(a, b CategoryTotal) int {
			if a.Amount != b.Amount {
				return cmp.Compare(b.Amount, a.Amount)
			}
			return cmp.Compare(a.Name, b.Name)
		})
		result.TopExpenses = result.TopExpenses[:min(3, len(result.TopExpenses))]
		return nil
	})
	return result, err
}
