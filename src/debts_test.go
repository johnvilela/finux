package main

import (
	"path/filepath"
	"strings"
	"testing"

	"finux/src/storage"
	"finux/src/transaction"
)

func TestDebtCommandLifecycle(t *testing.T) {
	h := newCardsHome(t)
	h.has(h.ok("debt", "--help"), "Manage debts")
	h.has(h.ok("debt"), "No debts")
	h.ok("debt", "add", "--title", "Personal loan", "--code", "LOAN", "--currency", "BRL", "--original", "1000", "--current", "1500", "--offer", "800")
	h.has(h.ok("debt", "list"), "LOAN", "Personal loan", "R$ 1.500,00")
	h.has(h.ok("debt", "show", "loan"), "R$ 1.000,00", "R$ 1.500,00", "R$ 800,00", "R$ 500,00")
	h.ok("debt", "edit", "LOAN", "--current", "none")
	if got := h.ok("debt", "show", "LOAN"); strings.Contains(got, "R$ 500,00") {
		t.Fatalf("cleared current balance still gives an increase:\n%s", got)
	}
	h.ok("debt", "archive", "LOAN", "--yes")
	h.has(h.ok("debt"), "No debts")
	h.has(h.ok("debt", "list", "--all"), "LOAN", "archived")
	h.ok("debt", "restore", "LOAN")
	h.has(h.ok("debt", "list"), "LOAN")
}

func TestDebtPaymentsAndSettlement(t *testing.T) {
	h := newCardsHome(t)
	h.ok("debt", "add", "--title", "Loan", "--currency", "BRL", "--original", "1000", "--current", "1500", "--offer", "800")
	h.ok("tx", "add", "--title", "Loan installments", "--value", "800", "--account", "NU", "--category", "OTHER", "--type", "expense", "--date", "17/11/2026", "--installments", "2")
	h.fail(1, "transaction", "debt", "link", "LOAN", "1", "999")
	h.has(h.ok("debt", "LOAN"), "Paid       R$ 0,00")
	h.ok("debt", "link", "LOAN", "1", "2")
	h.ok("debt", "link", "LOAN", "1")
	view := h.ok("debt", "LOAN")
	h.has(view, "Paid       R$ 400,00", "Loan installments", "Scheduled", "R$ 400,00")
	if strings.Contains(view, "Discount") {
		t.Fatalf("open debt shows a realized discount:\n%s", view)
	}
	h.fail(1, "future payments", "debt", "settle", "LOAN", "--yes")
	h.ok("debt", "unlink", "LOAN", "2")
	h.has(h.ok("tx", "show", "2"), "Loan installments")
	h.ok("debt", "settle", "LOAN", "--yes")
	view = h.ok("debt", "LOAN")
	h.has(view, "settled", "Discount   R$ 1.100,00", "17/11/2026")
	h.fail(1, "settled", "debt", "link", "LOAN", "2")
	h.ok("debt", "reopen", "LOAN")
	if got := h.ok("debt", "LOAN"); strings.Contains(got, "Discount") {
		t.Fatalf("reopened debt shows a realized discount:\n%s", got)
	}
}

func TestDebtRejectsIneligibleLinks(t *testing.T) {
	h := newCardsHome(t)
	h.ok("debt", "add", "--title", "Loan", "--currency", "BRL", "--original", "1000")
	h.ok("debt", "add", "--title", "Other loan", "--currency", "BRL", "--original", "2000")
	h.ok("ac", "add", "--name", "Dollar account", "--code", "USD", "--currency", "USD")
	h.ok("tx", "add", "--title", "Salary", "--value", "900", "--account", "NU", "--category", "SAL")
	h.ok("tx", "add", "--title", "Dollar payment", "--value", "800", "--account", "USD", "--category", "OTHER", "--type", "expense")
	h.ok("tx", "add", "--title", "Payment", "--value", "800", "--account", "NU", "--category", "OTHER", "--type", "expense")
	h.fail(1, "expense", "debt", "link", "LOAN", "1")
	h.fail(1, "currency", "debt", "link", "LOAN", "2")
	h.ok("debt", "link", "LOAN", "3")
	h.fail(1, "another debt", "debt", "link", "OLOAN", "3")
}

func TestDebtLinkedPaymentsStayValidOnEdit(t *testing.T) {
	h := newCardsHome(t)
	h.ok("debt", "add", "--title", "Loan", "--currency", "BRL", "--original", "1000", "--current", "1500")
	h.ok("ac", "add", "--name", "Dollar account", "--code", "USD", "--currency", "USD")
	h.ok("tx", "add", "--title", "Payment", "--value", "800", "--account", "NU", "--category", "OTHER", "--type", "expense")
	h.ok("debt", "link", "LOAN", "1")
	h.has(h.ok("tx", "show", "1"), "Debt      LOAN  Loan")
	h.fail(1, "same currency as debt LOAN", "tx", "edit", "1", "--account", "USD", "--value", "800")
	h.fail(1, "must stay an expense", "tx", "edit", "1", "--type", "income")
	h.ok("tx", "edit", "1", "--value", "700")
	h.has(h.ok("debt", "LOAN"), "Paid       R$ 700,00")
	h.ok("debt", "settle", "LOAN", "--yes")
	h.ok("tx", "edit", "1", "--value", "600")
	h.has(h.ok("debt", "LOAN"), "Paid       R$ 700,00", "Discount   R$ 800,00")
	h.ok("debt", "reopen", "LOAN")
	h.has(h.ok("debt", "LOAN"), "Paid       R$ 600,00")
}

func TestDebtWebData(t *testing.T) {
	home := webHome(t)
	succeed(t, home, "debt", "add", "--title", "Loan", "--currency", "BRL", "--original", "1000", "--current", "1500", "--offer", "45")
	succeed(t, home, "debt", "link", "LOAN", "2")
	succeed(t, home, "debt", "settle", "LOAN", "--yes")
	succeed(t, home, "debt", "add", "--title", "Unknown balance", "--currency", "EUR", "--original", "800")
	data := webData(t, webHandler(""), "")
	if got := webCodes(t, data, "debts", "code"); got != "LOAN UBALA" {
		t.Fatalf("debt codes = %q", got)
	}
	if got := at(t, data, "debts", 0, "discount", "minor"); got != "145500" {
		t.Fatalf("discount = %v", got)
	}
	if got := at(t, data, "debts", 1, "current"); got != "<nil>" {
		t.Fatalf("unknown current amount = %v", got)
	}
}

func TestDebtMCP(t *testing.T) {
	h := newMCPHome(t)
	h.ok("account_add", map[string]any{"name": "Nubank", "code": "NU", "currency": "BRL"})
	created := h.ok("debt_add", map[string]any{"title": "Loan", "currency": "BRL", "original": "1000", "current": "1500", "offer": "800"})
	h.want(created, "LOAN", "debt", "code")
	h.want(created, "50000", "debt", "increase", "minor")
	h.ok("transaction_add", map[string]any{"title": "Payment", "account": "NU", "category": "OTHER", "type": "expense", "value": "800"})
	ref := map[string]any{"debt": "LOAN"}
	h.ok("debt_link", map[string]any{"debt": "LOAN", "transactions": []string{"1"}})
	h.want(h.ok("debt_show", ref), "Payment", "transactions", 0, "title")
	h.want(h.ok("debt_settle", ref), "true", "confirm_required")
	h.want(h.ok("debt_list", nil), "open", "debts", 0, "status")
	h.want(h.ok("debt_settle", map[string]any{"debt": "LOAN", "confirm": true}), "70000", "debt", "discount", "minor")
	h.ok("debt_reopen", ref)
	h.ok("debt_edit", map[string]any{"debt": "LOAN", "current": "none"})
	h.want(h.ok("debt_show", ref), "<nil>", "debt", "current")
	h.ok("debt_unlink", map[string]any{"debt": "LOAN", "transactions": []string{"1"}})
	h.ok("debt_archive", ref)
	h.want(h.ok("debt_list", nil), "[]", "debts")
	h.ok("debt_restore", ref)
}

func TestDebtTelegram(t *testing.T) {
	home := webHome(t)
	succeed(t, home, "config", "telegram", "token", testToken)
	succeed(t, home, "config", "telegram", "allow", "42", "Reader")
	f := newFakeTelegram(t)
	startDaemon(t, home, f)
	for _, step := range []struct{ command, want string }{
		{"/debt add --title Loan --currency BRL --original 1000 --current 1500", "Debt LOAN created"},
		{"/debt", "<b>Debts</b>"},
		{"/debt LOAN", "R$ 500,00"},
		{"/debt link LOAN 2", "Debt payments linked"},
		{"/debt settle LOAN", "Confirm this debt change"},
		{"/debt settle LOAN --yes", "Debt LOAN settled"},
		{"/debt LOAN", "R$ 1.455,00"},
	} {
		if got := f.ask(42, step.command); !strings.Contains(got, step.want) {
			t.Fatalf("%s = %q, want %q", step.command, got, step.want)
		}
	}
}

func TestDebtMigrationKeepsTransactions(t *testing.T) {
	home := ledger(t)
	on(t, home, "2026-11-17", "tx", "add", "--title", "Market", "--value", "45", "--account", "INTER", "--category", "FOOD")
	path := filepath.Join(home, "finux.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDatabase(db)
	if err := db.Exec("DROP TABLE IF EXISTS debts").Error; err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasColumn(&transaction.Transaction{}, "debt_id") {
		for _, query := range []string{"DROP INDEX idx_transactions_debt_id", "ALTER TABLE transactions DROP COLUMN debt_id"} {
			if err := db.Exec(query).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := setupDatabase(path); err != nil {
		t.Fatal(err)
	}
	view, err := transaction.NewStore(db).Find(1)
	if err != nil || view.Title != "Market" || view.DebtID != 0 || !transactionsReady(db) {
		t.Fatalf("migrated transaction = %+v, %v", view, err)
	}
}
