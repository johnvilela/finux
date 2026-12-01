package main

import (
	"cmp"
	"flag"
	"fmt"
	"slices"
	"time"

	"finux/src/account"
	"finux/src/budget"
	"finux/src/card"
	"finux/src/goal"
	"finux/src/note"
	"finux/src/schedule"
	"finux/src/transaction"
	"finux/src/ui"

	"gorm.io/gorm"
)

func resumeHelp() string {
	return "Show your financial resume\n\n" +
		green.Render("Usage:") + " finux resume [options]\n" +
		"       finux rs [options]\n\n" +
		green.Render("Options:") + `
  --month <month>   Month of the incomes and expenses, MM/YYYY or YYYY/MM
                    (default: the month of today)
  --all             Include the accounts and the credit cards of other persons
  -h, --help        Show this help

The resume shows, for each currency, the incomes, the expenses and the top
expense categories of the month. A transfer and the payment of a credit card
bill do not count: a purchase with a card counts on the day of the purchase.
'Per day' is the expenses divided by the days of the month up to today.

The resume also shows the accounts with their balances, the credit card
bills to pay (up to the bill that is open now), the budgets with a period today and the goals. These are always
as they are today, also with --month.

'Scheduled' lists the occurrences of your schedules that are due and the
ones that come until the end of this month. 'After' is the total of the
balances of a currency after all of them. An occurrence on a credit card
is not in a balance. See 'finux sc --help'.

An account or a credit card with an owner belongs to another person (see
'finux ac --help'). The resume leaves out its balance, its bills, its
transactions and its schedules. With --all they count, and the name of the
person shows next to the account and the bill. The budgets and the goals
never count them.
`
}

func runResume(args []string, io streams) int {
	for _, arg := range args {
		if isHelp(arg) {
			return write(io, resumeHelp())
		}
	}
	var month string
	var all bool
	_, given, err := parse("resume", args, func(f *flag.FlagSet) {
		f.StringVar(&month, "month", "", "")
		f.BoolVar(&all, "all", false, "")
	}, 0)
	if err != nil {
		return exitStatus(io, "resume", err)
	}
	resume := ui.Resume{Today: today(), All: all}
	resume.Month = resume.Today[:len("2006-01")]
	if given["month"] {
		if resume.Month, err = card.ParsePeriod(month); err != nil {
			return exitStatus(io, "resume", usageError(fmt.Sprintf("invalid month %q: use MM/YYYY or YYYY/MM", month)))
		}
	}
	db, err := openLedger(io)
	if err == nil {
		defer closeDatabase(db)
		err = gatherResume(db, &resume)
	}
	if err != nil {
		return exitStatus(io, "resume", err)
	}
	if io.report != nil {
		*io.report = resumeReport(resume)
		return 0
	}
	return write(io, ui.ResumeView(resume, io.plain))
}

// monthDays returns the number of days of a YYYY-MM month up to the
// date of today: all of them for a month that ended, and 0 for a month
// that did not start.
func monthDays(month, today string) int {
	switch current := today[:len(month)]; {
	case month > current:
		return 0
	case month == current:
		day, _ := time.Parse("2006-01-02", today)
		return day.Day()
	}
	first, _ := time.Parse("2006-01", month)
	return first.AddDate(0, 1, -1).Day()
}

// monthFlows adds up the incomes and the expenses of transactions, for
// each currency. A transfer and a payment of a bill do not count.
func monthFlows(views []transaction.View) []ui.ResumeFlow {
	flows := map[string]*ui.ResumeFlow{}
	spent := map[string]map[uint]*ui.ResumeCategory{}
	for _, view := range views {
		if transaction.Neutral(view.Type) {
			continue
		}
		currency := view.Account.Currency
		flow := flows[currency]
		if flow == nil {
			flow = &ui.ResumeFlow{Currency: currency}
			flows[currency], spent[currency] = flow, map[uint]*ui.ResumeCategory{}
		}
		day := 0
		if date, err := time.Parse("2006-01-02", view.Date); err == nil {
			day = date.Day() - 1
		}
		if view.Type == transaction.Income {
			flow.Income += view.Amount
			flow.DailyIncome[day] += view.Amount
			continue
		}
		flow.Expenses -= view.Amount
		flow.Daily[day] -= view.Amount
		group := spent[currency][view.CategoryID]
		if group == nil {
			group = &ui.ResumeCategory{Category: view.Category}
			spent[currency][view.CategoryID] = group
		}
		group.Amount -= view.Amount
		group.Daily[day] -= view.Amount
	}
	result := make([]ui.ResumeFlow, 0, len(flows))
	for currency, flow := range flows {
		for _, group := range spent[currency] {
			flow.Categories = append(flow.Categories, *group)
		}
		slices.SortFunc(flow.Categories, func(a, b ui.ResumeCategory) int {
			return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.Category.Code, b.Category.Code))
		})
		result = append(result, *flow)
	}
	slices.SortFunc(result, func(a, b ui.ResumeFlow) int { return cmp.Compare(a.Currency, b.Currency) })
	return result
}

// gatherScheduled reads the occurrences of the schedules that wait, up
// to the last day of the month of today.
func gatherScheduled(db *gorm.DB, resume *ui.Resume) error {
	first, _ := time.Parse("2006-01-02", resume.Today[:len("2006-01")]+"-01")
	resume.ScheduledUntil = first.AddDate(0, 1, -1).Format("2006-01-02")
	// The open notes with a reminder in the same days.
	var err error
	if resume.Notes, err = note.NewStore(db).List(note.Filter{Until: resume.ScheduledUntil}, resume.Today); err != nil {
		return err
	}
	schedules, err := schedule.NewStore(db).List(false)
	if err != nil {
		return err
	}
	views, err := scheduleViews(db, schedules)
	if err != nil {
		return err
	}
	for _, view := range views {
		if !resume.All && !view.Account.Mine() {
			continue
		}
		for _, date := range view.Pending(resume.ScheduledUntil) {
			resume.Scheduled = append(resume.Scheduled, ui.ResumeOccurrence{View: view, Date: date})
		}
	}
	slices.SortStableFunc(resume.Scheduled, func(a, b ui.ResumeOccurrence) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.View.Code, b.View.Code))
	})
	return nil
}

// gatherResume reads what the resume shows. The resume has its month,
// the date of today and All, which adds the accounts and the credit
// cards of other persons.
func gatherResume(db *gorm.DB, resume *ui.Resume) error {
	resume.Days = monthDays(resume.Month, resume.Today)
	views, err := transaction.NewStore(db).List(transaction.Filter{Period: resume.Month, Mine: !resume.All})
	if err != nil {
		return err
	}
	resume.Flows = monthFlows(views)
	if first, err := time.Parse("2006-01", resume.Month); err == nil {
		before, err := transaction.NewStore(db).List(transaction.Filter{Period: first.AddDate(0, -1, 0).Format("2006-01"), Mine: !resume.All})
		if err != nil {
			return err
		}
		resume.Previous = monthFlows(before)
	}
	if resume.Accounts, err = account.NewStore(db).List(false, resume.Today); err != nil {
		return err
	}
	if !resume.All {
		resume.Accounts = account.Mine(resume.Accounts)
	}
	if err := gatherScheduled(db, resume); err != nil {
		return err
	}
	cards := card.NewStore(db)
	owners, err := cards.List(false)
	if err != nil {
		return err
	}
	if !resume.All {
		owners = card.Mine(owners)
	}
	resume.Cards = owners
	for _, owner := range owners {
		bills, err := cards.Bills(owner.ID)
		if err != nil {
			return err
		}
		// A bill that closes after the current one is not to pay yet: a
		// transaction in installments has a bill for each part.
		current, err := cards.Current(owner, resume.Today)
		if err != nil {
			return err
		}
		for _, bill := range bills {
			if !bill.IsPaid() && bill.Total() > 0 && bill.ClosesOn <= current.ClosesOn {
				resume.Bills = append(resume.Bills, ui.ResumeBill{Card: owner, Bill: bill})
			}
		}
	}
	slices.SortStableFunc(resume.Bills, func(a, b ui.ResumeBill) int { return cmp.Compare(a.Bill.DueOn, b.Bill.DueOn) })
	budgets, err := budget.NewStore(db).List(false, resume.Today)
	if err != nil {
		return err
	}
	for _, current := range budgets {
		if _, ok := current.Current(resume.Today); ok {
			resume.Budgets = append(resume.Budgets, current)
		}
	}
	resume.Goals, err = goal.NewStore(db).List(false)
	return err
}

// runDashboard opens the dashboard: the screen of 'finux' without a
// command. Without a database that it can read, it shows the help.
func runDashboard(io streams) int {
	db, err := openLedger(io)
	if err != nil {
		write(io, welcome())
		return exitStatus(io, "dashboard", err)
	}
	defer closeDatabase(db)
	load := func(month string) (ui.Resume, error) {
		resume := ui.Resume{Today: today(), Month: month}
		return resume, gatherResume(db, &resume)
	}
	resume, err := load(today()[:len("2006-01")])
	if err == nil {
		_, err = program(ui.NewDashboard(resume, load))
	}
	if err != nil {
		return exitStatus(io, "dashboard", err)
	}
	return 0
}
