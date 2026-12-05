package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"finux/src/debt"
	"finux/src/transaction"
	"finux/src/ui"

	"gorm.io/gorm"
)

// loadDebtPayments calculates progress and groups the eligible expenses for detail views.
func loadDebtPayments(db *gorm.DB, debts []debt.Debt, date string) (map[uint][]transaction.View, error) {
	ids := make([]uint, len(debts))
	byID := make(map[uint]*debt.Debt, len(debts))
	for i := range debts {
		d := &debts[i]
		ids[i], byID[d.ID] = d.ID, d
		d.Paid, d.Scheduled = d.SettledPaid, 0
	}
	views, err := transaction.NewStore(db).DebtPayments(ids)
	if err != nil {
		return nil, err
	}
	payments := make(map[uint][]transaction.View, len(debts))
	for _, view := range views {
		d := byID[view.DebtID]
		if d == nil || debtPaymentError(view, d.Currency) != nil {
			continue
		}
		payments[d.ID] = append(payments[d.ID], view)
		if d.SettledOn != "" {
			continue
		}
		total := &d.Paid
		if view.Date > date {
			total = &d.Scheduled
		}
		if view.Amount == math.MinInt64 || *total > math.MaxInt64+view.Amount {
			return nil, fmt.Errorf("debt %s: payment total is too large", d.Code)
		}
		*total -= view.Amount
	}
	return payments, nil
}

func debtPaymentError(view transaction.View, currency string) error {
	switch {
	case view.Type != transaction.Expense || view.Amount >= 0:
		return fmt.Errorf("transaction %d must be an expense", view.ID)
	case view.Account.Currency != currency:
		return fmt.Errorf("transaction %d must have the same currency as the debt", view.ID)
	case !view.Account.Mine():
		return fmt.Errorf("transaction %d belongs to another person", view.ID)
	}
	return nil
}

// changeDebtLinks applies a batch atomically. A transaction can pay one debt.
func changeDebtLinks(db *gorm.DB, ref string, ids []uint, unlink bool) error {
	if len(ids) == 0 || slices.Contains(ids, 0) {
		return usageError("give at least one valid transaction id")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		d, err := debt.NewStore(tx).Find(ref, false)
		if err != nil {
			return err
		}
		if d.SettledOn != "" {
			return debt.ErrSettled
		}
		transactions := transaction.NewStore(tx)
		for _, id := range ids {
			view, err := transactions.Find(id)
			if err != nil {
				return fmt.Errorf("transaction %d: %w", id, err)
			}
			next := d.ID
			if unlink {
				if view.DebtID != d.ID && view.DebtID != 0 {
					return fmt.Errorf("transaction %d is linked to another debt", id)
				}
				next = 0
			} else {
				if err := debtPaymentError(view, d.Currency); err != nil {
					return err
				}
				if view.DebtID != 0 && view.DebtID != d.ID {
					return fmt.Errorf("transaction %d is linked to another debt", id)
				}
			}
			if view.DebtID != next {
				if err := tx.Model(&view.Transaction).UpdateColumn("debt_id", next).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func settleDebt(db *gorm.DB, id uint, date string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		store := debt.NewStore(tx)
		d, err := store.Find(strconv.FormatUint(uint64(id), 10), false)
		if err != nil {
			return err
		}
		if d.SettledOn != "" {
			return debt.ErrSettled
		}
		debts := []debt.Debt{d}
		if _, err := loadDebtPayments(tx, debts, date); err != nil {
			return err
		}
		d = debts[0]
		if d.Scheduled > 0 {
			return errors.New("debt has future payments; unlink them or settle after they are paid")
		}
		if d.Paid == 0 && (d.Offer == nil || *d.Offer != 0) {
			return errors.New("link the expenses paid before settling, or give a zero offer if the debt was waived")
		}
		return store.Settle(id, date, d.Paid)
	})
}

func (c debtCommand) link(args []string) error   { return c.changeLinks(args, false) }
func (c debtCommand) unlink(args []string) error { return c.changeLinks(args, true) }

func (c debtCommand) changeLinks(args []string, unlink bool) error {
	if len(args) < 2 {
		return usageError("give the debt code or id and at least one transaction id")
	}
	ids, err := parseDebtIDs(args[1:])
	if err != nil {
		return err
	}
	message := "Debt payments linked"
	if unlink {
		message = "Debt payments unlinked"
	}
	return c.print(ui.Success(message)+"\n", changeDebtLinks(c.db, args[0], ids, unlink))
}

func parseDebtIDs(values []string) ([]uint, error) {
	ids := make([]uint, len(values))
	for i, value := range values {
		id, err := strconv.ParseUint(value, 10, 63)
		if err != nil || id == 0 || uint64(uint(id)) != id {
			return nil, usageError(fmt.Sprintf("invalid transaction id %q", value))
		}
		ids[i] = uint(id)
	}
	return ids, nil
}

func (c debtCommand) settle(args []string) error {
	d, err := c.confirm(args, "settle", "Settle")
	if err != nil {
		return err
	}
	return c.print(ui.Success("Debt "+d.Code+" settled")+"\n", settleDebt(c.db, d.ID, today()))
}

func (c debtCommand) reopen(args []string) error {
	positional, _, err := parse("reopen", args, nil, 1)
	if err != nil {
		return err
	}
	d, err := c.find(reference(positional), false)
	if err != nil {
		return err
	}
	if d.SettledOn == "" {
		return fmt.Errorf("debt %s is already open", d.Code)
	}
	return c.print(ui.Success("Debt "+d.Code+" reopened")+"\n", c.store.Reopen(d.ID))
}
