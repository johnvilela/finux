package main

import (
	"fmt"

	"finux/src/debt"
	"finux/src/mcp"

	"gorm.io/gorm"
)

type debtJSON struct {
	ID          uint      `json:"id"`
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
	Archived    bool      `json:"archived"`
	DueDate     string    `json:"due_date,omitempty"`
	SettledOn   string    `json:"settled_on,omitempty"`
	Original    cashJSON  `json:"original"`
	Current     *cashJSON `json:"current,omitempty"`
	Offer       *cashJSON `json:"offer,omitempty"`
	Increase    *cashJSON `json:"increase,omitempty"`
	Discount    *cashJSON `json:"discount,omitempty"`
	Paid        cashJSON  `json:"paid"`
	Scheduled   cashJSON  `json:"scheduled"`
}

func debtResult(d debt.Debt, date string) debtJSON {
	amount := func(value *int64) *cashJSON {
		if value == nil {
			return nil
		}
		return new(cash(*value, d.Currency))
	}
	return debtJSON{
		ID: d.ID, Code: d.Code, Title: d.Title, Description: d.Description, Currency: d.Currency,
		Status: d.Status(date), Archived: d.Archived(), DueDate: d.DueDate, SettledOn: d.SettledOn,
		Original: cash(d.Original, d.Currency), Current: amount(d.Current), Offer: amount(d.Offer),
		Increase: amount(d.Increase()), Discount: amount(d.Discount()),
		Paid: cash(d.Paid, d.Currency), Scheduled: cash(d.Scheduled, d.Currency),
	}
}

func debtResults(db *gorm.DB, includeArchived bool, date string) ([]debtJSON, error) {
	debts, err := debt.NewStore(db).List(includeArchived)
	if err != nil {
		return nil, err
	}
	if _, err := loadDebtPayments(db, debts, date); err != nil {
		return nil, err
	}
	results := make([]debtJSON, len(debts))
	for i, d := range debts {
		results[i] = debtResult(d, date)
	}
	return results, nil
}

func showDebtResult(db *gorm.DB, ref string) (any, error) {
	d, err := debt.NewStore(db).Find(ref, true)
	if err != nil {
		return nil, err
	}
	date := today()
	debts := []debt.Debt{d}
	payments, err := loadDebtPayments(db, debts, date)
	if err != nil {
		return nil, err
	}
	return map[string]any{"debt": debtResult(debts[0], date), "transactions": transactionResults(payments[d.ID])}, nil
}

func debtTools() []mcp.Tool {
	type list struct {
		IncludeArchived bool `json:"include_archived,omitempty" mcp:"Include debts you archived"`
	}
	type ref struct {
		Debt string `json:"debt" mcp:"Code or id of the debt"`
	}
	type add struct {
		Title       string  `json:"title" mcp:"Title of the debt"`
		Currency    string  `json:"currency" mcp:"Currency of the debt; it cannot change later" enum:"USD,EUR,BRL,BTC"`
		Original    string  `json:"original" mcp:"Original amount, as text in the debt currency"`
		Code        *string `json:"code,omitempty" mcp:"Short code; defaults to a code made from the title"`
		Description *string `json:"description,omitempty" mcp:"Description of the debt"`
		Current     *string `json:"current,omitempty" mcp:"Latest balance from the creditor before the linked payments"`
		Offer       *string `json:"offer,omitempty" mcp:"Amount offered to settle the debt"`
		DueDate     *string `json:"due_date,omitempty" mcp:"Due date"`
	}
	type edit struct {
		Debt        string  `json:"debt" mcp:"Code or id of the debt"`
		Title       *string `json:"title,omitempty" mcp:"New title"`
		Original    *string `json:"original,omitempty" mcp:"Original amount, as text in the debt currency"`
		Code        *string `json:"code,omitempty" mcp:"New short code"`
		Description *string `json:"description,omitempty" mcp:"New description; send an empty string to clear it"`
		Current     *string `json:"current,omitempty" mcp:"Creditor balance before the linked payments; send none to clear it"`
		Offer       *string `json:"offer,omitempty" mcp:"Amount offered to settle; send none to clear it"`
		DueDate     *string `json:"due_date,omitempty" mcp:"Due date; send none to clear it"`
	}
	type links struct {
		Debt         string   `json:"debt" mcp:"Code or id of the debt"`
		Transactions []string `json:"transactions" mcp:"Transaction ids as strings, one per expense or installment"`
	}
	type settle struct {
		Debt    string `json:"debt" mcp:"Code or id of the debt"`
		Confirm bool   `json:"confirm,omitempty" mcp:"Set true after the user confirms that the creditor settled the debt"`
	}
	changeLinks := func(db *gorm.DB, a links, unlink bool) (any, error) {
		ids, err := parseDebtIDs(a.Transactions)
		if err != nil {
			return nil, err
		}
		if err := changeDebtLinks(db, a.Debt, ids, unlink); err != nil {
			return nil, err
		}
		return showDebtResult(db, a.Debt)
	}
	return []mcp.Tool{
		reads(tool("debt_list", "List debts, balances, offers and payment progress.", func(db *gorm.DB, a list) (any, error) {
			results, err := debtResults(db, a.IncludeArchived, today())
			return map[string]any{"debts": results}, err
		})),
		reads(tool("debt_show", "Show one debt and the expenses linked to it. Future installments count as scheduled. Discount is available after settlement if the creditor balance is known.", func(db *gorm.DB, a ref) (any, error) {
			return showDebtResult(db, a.Debt)
		})),
		tool("debt_add", "Create a debt with the original amount and an optional creditor balance and settlement offer.", func(db *gorm.DB, a add) (any, error) {
			d, err := addDebt(debt.NewStore(db), a.Currency, debtValues{
				Title: &a.Title, Original: &a.Original, Code: a.Code, Description: a.Description, Current: a.Current, Offer: a.Offer, Due: a.DueDate,
			})
			return map[string]any{"debt": debtResult(d, today())}, err
		}),
		tool("debt_edit", "Change a debt. Give only the fields to change. Reopen a settled debt before correcting its amounts.", func(db *gorm.DB, a edit) (any, error) {
			store := debt.NewStore(db)
			d, err := store.Find(a.Debt, false)
			if err != nil {
				return nil, err
			}
			d, err = editDebt(store, d, debtValues{
				Title: a.Title, Original: a.Original, Code: a.Code, Description: a.Description, Current: a.Current, Offer: a.Offer, Due: a.DueDate,
			})
			if err != nil {
				return nil, err
			}
			return showDebtResult(db, d.Code)
		}),
		tool("debt_link", "Link existing expenses or installments to a debt. Each expense can pay one debt in the same currency.", func(db *gorm.DB, a links) (any, error) {
			return changeLinks(db, a, false)
		}),
		tool("debt_unlink", "Remove payment links from a debt. The expense transactions stay in the ledger.", func(db *gorm.DB, a links) (any, error) {
			return changeLinks(db, a, true)
		}),
		tool("debt_settle", "Record that the creditor settled the debt. Confirm with the user first. Settlement records the paid total and calculates any discount.", func(db *gorm.DB, a settle) (any, error) {
			d, err := debt.NewStore(db).Find(a.Debt, false)
			if err != nil {
				return nil, err
			}
			if !a.Confirm {
				return confirmation(fmt.Sprintf("Has the creditor settled debt %s (%s)?", d.Code, d.Title)), nil
			}
			if err := settleDebt(db, d.ID, today()); err != nil {
				return nil, err
			}
			return showDebtResult(db, a.Debt)
		}),
		tool("debt_reopen", "Reopen a settled debt to correct its amounts or payment links.", func(db *gorm.DB, a ref) (any, error) {
			store := debt.NewStore(db)
			d, err := store.Find(a.Debt, false)
			if err != nil {
				return nil, err
			}
			if err := store.Reopen(d.ID); err != nil {
				return nil, err
			}
			return showDebtResult(db, a.Debt)
		}),
		tool("debt_archive", "Archive a debt and keep its payment links.", func(db *gorm.DB, a ref) (any, error) {
			store := debt.NewStore(db)
			d, err := store.Find(a.Debt, false)
			if err != nil {
				return nil, err
			}
			if err := store.Archive(d.ID); err != nil {
				return nil, err
			}
			return showDebtResult(db, a.Debt)
		}),
		tool("debt_restore", "Restore an archived debt and keep its payment links.", func(db *gorm.DB, a ref) (any, error) {
			store := debt.NewStore(db)
			d, err := store.Find(a.Debt, true)
			if err != nil {
				return nil, err
			}
			if err := store.Restore(d.ID); err != nil {
				return nil, err
			}
			return showDebtResult(db, a.Debt)
		}),
	}
}
