package main

import (
	"path/filepath"
	"strings"
	"testing"

	"finux/src/storage"
	"finux/src/ui"
)

// The tests use the database of newCardsHome: the account NU in BRL with
// R$ 5.000,00 and the credit card VISA (closing day 25, due day 5). The
// date of today is 17/11/2026.

func TestResumeOfAnEmptyMonth(t *testing.T) {
	h := newCardsHome(t)
	out := h.ok("resume")
	h.has(out, "Resume of November 2026\n", "Today       17/11/2026 (day 17 of 30)\n",
		"No incomes or expenses in this month.\n", "Accounts\n", "NU    Nubank  R$ 5.000,00\n", "Total BRL  R$ 5.000,00\n")
	for _, absent := range []string{"Bills", "Budgets", "Goals", "Month in"} {
		if strings.Contains(out, absent) {
			t.Errorf("empty resume has %q:\n%s", absent, out)
		}
	}
	if got := h.ok("rs"); got != out {
		t.Fatalf("rs = %q, want the same as resume", got)
	}
}

func TestResume(t *testing.T) {
	h := newCardsHome(t)
	h.ok("ac", "a", "--name", "Wise", "--currency", "USD", "--code", "WISE", "--balance", "50")
	add := func(title, value, account, category, date string) {
		t.Helper()
		h.ok("tx", "a", "--title", title, "--value", value, "--account", account, "--category", category, "--date", date)
	}
	add("Salary", "3000", "NU", "SAL", "05/11/2026")
	add("Market", "300", "NU", "FOOD", "10/11/2026")
	add("Cinema", "150", "NU", "FUN", "12/11/2026")
	add("Dinner", "100", "VISA", "FOOD", "15/11/2026")
	add("Rent", "1000", "NU", "HOME", "10/10/2026")
	add("Book", "20", "WISE", "EDU", "02/11/2026")
	// A transfer is not an income and not an expense.
	h.ok("ac", "a", "--name", "Wallet", "--currency", "BRL", "--code", "CASH")
	h.ok("tx", "a", "--title", "Cash", "--value", "200", "--type", "transfer", "--account", "NU", "--to", "CASH", "--date", "03/11/2026")
	h.ok("bg", "add", "--title", "Food", "--limit", "800", "--currency", "BRL", "--categories", "FOOD", "--every", "month", "--code", "FOOD")
	h.ok("bg", "add", "--title", "Trip", "--limit", "900", "--currency", "BRL", "--start", "01/12/2026", "--until", "31/12/2026", "--code", "LATER")
	h.ok("gl", "add", "--title", "Trip to Japan", "--type", "save", "--target", "10000", "--currency", "BRL", "--due", "30/06/2027", "--code", "TRIP")

	out := h.ok("resume")
	h.has(out, "Resume of November 2026\n", "Today       17/11/2026 (day 17 of 30)\n",
		"Month in BRL\n", "Income      R$ 3.000,00\n", "Expenses    R$ 550,00\n", "Net         R$ 2.450,00\n", "Per day     R$ 32,35\n",
		"Top expenses in BRL\n", "FOOD  Food      72%  R$ 400,00\n", "FUN   Leisure   27%  R$ 150,00\n",
		"Month in USD\n", "Income      $0.00\n", "Expenses    $20.00\n", "Net         -$20.00\n",
		"Accounts\n", "NU    Nubank  R$ 6.350,00\n", "CASH  Wallet    R$ 200,00\n", "Total BRL  R$ 6.550,00\n", "Total USD  $30.00\n",
		"Bills to pay\n", "VISA  12/2026  open    05/12/2026  R$ 100,00\n",
		"Budgets\n", "FOOD  Food   ok      50%  R$ 400,00  R$ 800,00\n",
		"Goals\n", "TRIP  Trip to Japan  active  30/06/2027  0%  R$ 0,00  R$ 10.000,00\n")
	for _, absent := range []string{"Rent", "HOME", "LATER", "XFER"} {
		if strings.Contains(out, absent) {
			t.Errorf("resume of November has %q:\n%s", absent, out)
		}
	}

	// Another month changes the incomes and expenses only.
	october := h.ok("resume", "--month", "10/2026")
	h.has(october, "Resume of October 2026\n", "Today       17/11/2026\n", "Month in BRL\n", "Income      R$ 0,00\n", "Expenses    R$ 1.000,00\n",
		"Net         -R$ 1.000,00\n", "Per day     R$ 32,25\n", "HOME  Housing   100%  R$ 1.000,00\n", "Total BRL  R$ 6.550,00\n", "Bills to pay\n")
	if strings.Contains(october, "day 17 of") || strings.Contains(october, "Month in USD") {
		t.Errorf("resume of October:\n%s", october)
	}
	if got := h.ok("resume", "--month", "2026/10"); got != october {
		t.Fatalf("--month 2026/10 = %q, want the same as 10/2026", got)
	}
	// A month that did not start has no average per day.
	if december := h.ok("resume", "--month", "12/2026"); !strings.Contains(december, "Resume of December 2026\n") || strings.Contains(december, "Per day") {
		t.Errorf("resume of December:\n%s", december)
	}

	h.fail(2, "invalid month", "resume", "--month", "2026")
	h.fail(2, "invalid month", "resume", "--month", "17/11/2026")
	h.fail(2, "unexpected argument", "resume", "extra")
	h.has(h.ok("resume", "--help"), "Usage: finux resume", "--month")
}

func TestResumeHidesTheBillsAfterTheCurrentOne(t *testing.T) {
	h := newCardsHome(t)
	h.ok("tx", "a", "--title", "Notebook", "--value", "300", "--installments", "3", "--account", "VISA", "--category", "SHOP")
	out := h.ok("resume")
	h.has(out, "Bills to pay\n", "VISA  12/2026  open    05/12/2026  R$ 100,00\n", "Expenses    R$ 100,00\n")
	for _, absent := range []string{"01/2027", "02/2027"} {
		if strings.Contains(out, absent) {
			t.Errorf("resume shows the bill %s:\n%s", absent, out)
		}
	}
}

// otherPersonHome adds to newCardsHome the account ANA and the credit
// card MANA of another person, with transactions of the two persons.
func otherPersonHome(t *testing.T) cardsHome {
	t.Helper()
	h := newCardsHome(t)
	h.ok("ac", "a", "--name", "Conta Ana", "--currency", "BRL", "--code", "ANA", "--balance", "1000", "--owner", "Ana")
	h.ok("cc", "add", "--name", "Master Ana", "--currency", "BRL", "--limit", "1000", "--closing", "25", "--due", "5", "--code", "MANA", "--owner", "Ana")
	add := func(title, value, account, category, date string, more ...string) {
		t.Helper()
		h.ok(append([]string{"tx", "a", "--title", title, "--value", value, "--account", account, "--category", category, "--date", date}, more...)...)
	}
	h.ok("bg", "add", "--title", "Food", "--limit", "800", "--currency", "BRL", "--categories", "FOOD", "--every", "month", "--code", "FOOD")
	h.ok("gl", "add", "--title", "Trip to Japan", "--type", "save", "--target", "10000", "--currency", "BRL", "--due", "30/06/2027", "--code", "TRIP")
	add("Salary", "3000", "NU", "SAL", "05/11/2026")
	add("Market", "300", "NU", "FOOD", "10/11/2026")
	add("Dinner", "100", "VISA", "FOOD", "15/11/2026")
	add("Her market", "70", "ANA", "FOOD", "11/11/2026")
	add("Her dinner", "90", "MANA", "FOOD", "12/11/2026")
	add("Mine saved", "400", "NU", "SAL", "06/11/2026", "--goal", "TRIP")
	add("Hers saved", "250", "ANA", "SAL", "06/11/2026", "--goal", "TRIP")
	return h
}

func TestResumeLeavesOutOtherPersons(t *testing.T) {
	h := otherPersonHome(t)
	out := h.ok("resume")
	h.has(out, "Income      R$ 3.400,00\n", "Expenses    R$ 400,00\n",
		"NU    Nubank  R$ 8.100,00\n", "Total BRL  R$ 8.100,00\n",
		"VISA  12/2026  open    05/12/2026  R$ 100,00\n",
		"FOOD  Food   ok      50%  R$ 400,00  R$ 800,00\n",
		"TRIP  Trip to Japan  active  30/06/2027  4%  R$ 400,00  R$ 10.000,00\n")
	for _, absent := range []string{"ANA", "Ana", "MANA"} {
		if strings.Contains(out, absent) {
			t.Errorf("resume has %q:\n%s", absent, out)
		}
	}

	all := h.ok("resume", "--all")
	h.has(all, "Income      R$ 3.650,00\n", "Expenses    R$ 560,00\n",
		"ANA   Conta Ana (Ana)  R$ 1.180,00\n", "NU    Nubank           R$ 8.100,00\n", "Total BRL  R$ 9.280,00\n",
		"MANA (Ana)  12/2026  open    05/12/2026   R$ 90,00\n", "VISA        12/2026  open    05/12/2026  R$ 100,00\n",
		// The budgets and the goals never count the other persons.
		"FOOD  Food   ok      50%  R$ 400,00  R$ 800,00\n",
		"TRIP  Trip to Japan  active  30/06/2027  4%  R$ 400,00  R$ 10.000,00\n")
	h.has(h.ok("resume", "--help"), "--all")
	if got := h.ok("rs", "--all", "--month", "11/2026"); got != all {
		t.Fatalf("rs --all --month = %q, want the same as resume --all", got)
	}
}

func TestTransactionsLeaveOutOtherPersons(t *testing.T) {
	h := otherPersonHome(t)
	list := h.ok("tx", "list")
	h.has(list, "Market", "Dinner", "Salary", "Mine saved", "4 transactions\n")
	for _, absent := range []string{"Her market", "Her dinner", "Hers saved"} {
		if strings.Contains(list, absent) {
			t.Errorf("tx list has %q:\n%s", absent, list)
		}
	}
	h.has(h.ok("tx", "list", "--all"), "Her market", "Her dinner", "Hers saved", "Market", "7 transactions\n")
	h.has(h.ok("tx", "list", "--account", "ANA"), "Her market", "Hers saved", "2 transactions\n")
	h.has(h.ok("tx", "list", "--account", "MANA"), "Her dinner", "1 transaction\n")
	if got := h.ok("tx", "list", "--category", "FOOD"); strings.Contains(got, "Her") {
		t.Errorf("tx list --category has a transaction of another person:\n%s", got)
	}
	h.has(h.ok("tx", "--help"), "--all                 Include the transactions of other persons")

	budget := h.ok("bg", "FOOD")
	h.has(budget, "Market", "Dinner")
	if strings.Contains(budget, "Her") {
		t.Errorf("budget details have a transaction of another person:\n%s", budget)
	}
	goal := h.ok("gl", "TRIP")
	h.has(goal, "R$ 400,00", "Mine saved")
	if strings.Contains(goal, "Hers saved") {
		t.Errorf("goal details have a transaction of another person:\n%s", goal)
	}
}

// The dashboard also needs the incomes and the expenses of each day,
// the month before and the limit in use of the credit cards.
func TestResumeGathersTheDaysAndTheCards(t *testing.T) {
	h := newCardsHome(t)
	for _, add := range [][]string{
		{"Market", "300", "NU", "FOOD", "10/11/2026"}, {"Bread", "20", "NU", "FOOD", "10/11/2026"}, {"Dinner", "100", "VISA", "FOOD", "15/11/2026"},
		{"Salary", "3000", "NU", "SAL", "05/11/2026"}, {"Rent", "1000", "NU", "HOME", "10/10/2026"}, {"Old salary", "2000", "NU", "SAL", "05/10/2026"},
	} {
		h.ok("tx", "a", "--title", add[0], "--value", add[1], "--account", add[2], "--category", add[3], "--date", add[4])
	}
	db, err := storage.Open(filepath.Join(h.home, "finux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeDatabase(db)
	resume := ui.Resume{Today: "2026-11-17", Month: "2026-11"}
	if err := gatherResume(db, &resume); err != nil {
		t.Fatal(err)
	}
	if len(resume.Flows) != 1 || len(resume.Flows[0].Categories) != 1 {
		t.Fatalf("flows = %+v, want one in BRL with one category", resume.Flows)
	}
	flow, days := resume.Flows[0], [31]int64{9: 32000, 14: 10000}
	if flow.Daily != days || flow.Categories[0].Daily != days {
		t.Errorf("daily = %v and %v, want %v", flow.Daily, flow.Categories[0].Daily, days)
	}
	if want := ([31]int64{4: 300000}); flow.DailyIncome != want {
		t.Errorf("daily income = %v, want %v", flow.DailyIncome, want)
	}
	if len(resume.Previous) != 1 || resume.Previous[0].Expenses != 100000 || resume.Previous[0].Income != 200000 || resume.Previous[0].Daily[9] != 100000 {
		t.Errorf("previous = %+v, want the flows of October", resume.Previous)
	}
	if len(resume.Cards) != 1 || resume.Cards[0].Code != "VISA" || resume.Cards[0].Used != 10000 || resume.Cards[0].Limit != 500000 {
		t.Errorf("cards = %+v, want VISA with R$ 100,00 of R$ 5.000,00", resume.Cards)
	}
}
