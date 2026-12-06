package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var categoryColor = regexp.MustCompile("^#[0-9A-Fa-f]{6}$")

func (s *Session) categoryIndex(data ledger, id ID) int {
	i := slices.IndexFunc(data.Categories, func(c Category) bool { return c.ID == id })
	if i < 0 || s.budgetIndex(data, data.Categories[i].BudgetID) < 0 {
		return -1
	}
	return i
}

func (s *Session) Categories(budgetID ID) ([]Category, error) {
	var categories []Category
	err := s.service.repo.View(func(data ledger) error {
		if s.budgetIndex(data, budgetID) < 0 {
			return ErrNotFound
		}
		for _, c := range data.Categories {
			if c.BudgetID == budgetID {
				categories = append(categories, c)
			}
		}
		return nil
	})
	return categories, err
}

func (s *Session) AddCategory(budgetID ID, name string, kind Kind, color string) (Category, error) {
	return s.saveCategory(0, budgetID, name, kind, color)
}

func (s *Session) UpdateCategory(id ID, name string, kind Kind, color string) (Category, error) {
	if id <= 0 {
		return Category{}, ErrNotFound
	}
	return s.saveCategory(id, 0, name, kind, color)
}

func (s *Session) saveCategory(id, budgetID ID, name string, kind Kind, color string) (Category, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 || (kind != Income && kind != Expense) || !categoryColor.MatchString(color) {
		return Category{}, fmt.Errorf("%w: название, тип или цвет категории", ErrInvalid)
	}
	var out Category
	err := s.service.repo.Update(func(data *ledger) error {
		i := -1
		if id != 0 {
			i = s.categoryIndex(*data, id)
			if i < 0 || data.Categories[i].CreatorID != s.id {
				return ErrNotFound
			}
			out = data.Categories[i]
			if out.Kind != kind && categoryUsed(*data, id) {
				return ErrConflict
			}
		} else {
			if s.budgetIndex(*data, budgetID) < 0 {
				return ErrNotFound
			}
			out = Category{ID: data.nextID(), BudgetID: budgetID, CreatorID: s.id}
		}
		for _, c := range data.Categories {
			if c.BudgetID == out.BudgetID && c.ID != out.ID && c.Kind == kind && c.Name == name {
				return ErrConflict
			}
		}
		out.Name, out.Kind, out.Color = name, kind, color
		if i >= 0 {
			data.Categories[i] = out
		} else {
			data.Categories = append(data.Categories, out)
		}
		return nil
	})
	return out, err
}

func categoryUsed(data ledger, id ID) bool {
	return slices.ContainsFunc(data.Transactions, func(tx Transaction) bool { return tx.CategoryID == id }) ||
		slices.ContainsFunc(data.Limits, func(limit MonthlyBudget) bool { return limit.CategoryID == id })
}

func (s *Session) DeleteCategory(id ID) error {
	return s.service.repo.Update(func(data *ledger) error {
		i := s.categoryIndex(*data, id)
		if i < 0 || data.Categories[i].CreatorID != s.id {
			return ErrNotFound
		}
		if slices.ContainsFunc(data.Transactions, func(tx Transaction) bool { return tx.CategoryID == id }) {
			return ErrConflict
		}
		data.Limits = slices.DeleteFunc(data.Limits, func(limit MonthlyBudget) bool { return limit.CategoryID == id })
		data.Categories = slices.Delete(data.Categories, i, i+1)
		return nil
	})
}

func (s *Session) transactionIndex(data ledger, id ID) int {
	i := slices.IndexFunc(data.Transactions, func(tx Transaction) bool { return tx.ID == id })
	if i < 0 || s.categoryIndex(data, data.Transactions[i].CategoryID) < 0 {
		return -1
	}
	return i
}

func (s *Session) AddTransaction(builder TransactionBuilder) (Transaction, error) {
	return s.saveTransaction(0, builder)
}

func (s *Session) TryAddTransaction(builder TransactionBuilder) bool {
	_, err := s.AddTransaction(builder)
	return err == nil
}

func (s *Session) UpdateTransaction(id ID, builder TransactionBuilder) (Transaction, error) {
	if id <= 0 {
		return Transaction{}, ErrNotFound
	}
	return s.saveTransaction(id, builder)
}

func (s *Session) saveTransaction(id ID, builder TransactionBuilder) (Transaction, error) {
	tx, err := builder.Build()
	if err != nil {
		return Transaction{}, err
	}
	err = s.service.repo.Update(func(data *ledger) error {
		c := s.categoryIndex(*data, tx.CategoryID)
		if c < 0 {
			return ErrNotFound
		}
		category := data.Categories[c]
		tx.AuthorID, tx.Kind = s.id, category.Kind
		if id == 0 {
			tx.ID = data.nextID()
			data.Transactions = append(data.Transactions, tx)
			return nil
		}
		i := s.transactionIndex(*data, id)
		if i < 0 || data.Transactions[i].AuthorID != s.id {
			return ErrNotFound
		}
		previousCategory := s.categoryIndex(*data, data.Transactions[i].CategoryID)
		if data.Categories[previousCategory].BudgetID != category.BudgetID {
			return ErrInvalid
		}
		tx.ID = id
		data.Transactions[i] = tx
		return nil
	})
	if err != nil {
		return Transaction{}, err
	}
	s.service.logger.Log(fmt.Sprintf("Операция #%d сохранена, сумма %s руб.", tx.ID, tx.Amount))
	return tx, nil
}

func (s *Session) DeleteTransaction(id ID) error {
	return s.service.repo.Update(func(data *ledger) error {
		i := s.transactionIndex(*data, id)
		if i < 0 || data.Transactions[i].AuthorID != s.id {
			return ErrNotFound
		}
		data.Transactions = slices.Delete(data.Transactions, i, i+1)
		return nil
	})
}

func (s *Session) Transaction(id ID) (Transaction, error) {
	var tx Transaction
	err := s.service.repo.View(func(data ledger) error {
		i := s.transactionIndex(data, id)
		if i < 0 {
			return ErrNotFound
		}
		tx = data.Transactions[i]
		return nil
	})
	return tx, err
}

func (f Filter) valid() bool {
	return (f.Kind == "" || f.Kind == Income || f.Kind == Expense) &&
		(f.From == "" || validDate("2006-01-02", f.From)) &&
		(f.To == "" || validDate("2006-01-02", f.To)) &&
		(f.From == "" || f.To == "" || f.From <= f.To)
}

func (f Filter) matches(tx Transaction) bool {
	return (f.CategoryID == 0 || tx.CategoryID == f.CategoryID) &&
		(f.Kind == "" || f.Kind == tx.Kind) &&
		(f.From == "" || tx.Date >= f.From) &&
		(f.To == "" || tx.Date <= f.To)
}

func transactions(data ledger, budgetID ID, month string, filter Filter) []Transaction {
	ids := make(map[ID]bool)
	for _, c := range data.Categories {
		if c.BudgetID == budgetID {
			ids[c.ID] = true
		}
	}
	var rows []Transaction
	for _, tx := range data.Transactions {
		if ids[tx.CategoryID] && (month == "" || strings.HasPrefix(tx.Date, month+"-")) && filter.matches(tx) {
			rows = append(rows, tx)
		}
	}
	slices.SortStableFunc(rows, func(a, b Transaction) int { return strings.Compare(a.Date, b.Date) })
	return rows
}

func (s *Session) Transactions(budgetID ID, filter Filter) ([]Transaction, error) {
	if !filter.valid() {
		return nil, ErrInvalid
	}
	var rows []Transaction
	err := s.service.repo.View(func(data ledger) error {
		if s.budgetIndex(data, budgetID) < 0 {
			return ErrNotFound
		}
		rows = transactions(data, budgetID, "", filter)
		return nil
	})
	return rows, err
}

func (s *Session) GetBalance(budgetID ID, month string) (Money, error) {
	if !validDate("2006-01", month) {
		return 0, ErrInvalid
	}
	rows, err := s.Transactions(budgetID, Filter{})
	if err != nil {
		return 0, err
	}
	s.service.mu.RLock()
	strategy := s.service.strategy
	s.service.mu.RUnlock()
	return strategy.Calculate(rows, month), nil
}

func (s *Session) SetLimit(categoryID ID, month string, amount Money) (MonthlyBudget, error) {
	if err := validateAmount(amount); err != nil {
		return MonthlyBudget{}, err
	}
	if !validDate("2006-01", month) {
		return MonthlyBudget{}, ErrInvalid
	}
	limit := MonthlyBudget{CategoryID: categoryID, Month: month, Amount: amount}
	err := s.service.repo.Update(func(data *ledger) error {
		i := s.categoryIndex(*data, categoryID)
		if i < 0 {
			return ErrNotFound
		}
		if data.Categories[i].Kind != Expense {
			return ErrInvalid
		}
		j := slices.IndexFunc(data.Limits, func(m MonthlyBudget) bool {
			return m.CategoryID == categoryID && m.Month == month
		})
		if j >= 0 {
			data.Limits[j] = limit
		} else {
			data.Limits = append(data.Limits, limit)
		}
		return nil
	})
	return limit, err
}

func (s *Session) CheckBudget(categoryID ID, month string) (LimitStatus, error) {
	if !validDate("2006-01", month) {
		return LimitStatus{}, ErrInvalid
	}
	var status LimitStatus
	err := s.service.repo.View(func(data ledger) error {
		i := s.categoryIndex(data, categoryID)
		if i < 0 {
			return ErrNotFound
		}
		category := data.Categories[i]
		for _, limit := range data.Limits {
			if limit.CategoryID != categoryID || limit.Month != month {
				continue
			}
			rows := transactions(data, category.BudgetID, month, Filter{CategoryID: categoryID, Kind: Expense})
			_, spent := totals(rows, "")
			status = LimitStatus{MonthlyBudget: limit, Spent: spent, Remaining: limit.Amount - spent}
			if status.Remaining <= (limit.Amount-1)/10 {
				status.Warning = fmt.Sprintf("Категория «%s»: остаток %s руб. при лимите %s руб.", category.Name, status.Remaining, limit.Amount)
			}
			return nil
		}
		return ErrNotFound
	})
	if err == nil && status.Warning != "" {
		s.service.notifier.Notify(status.Warning)
	}
	return status, err
}
