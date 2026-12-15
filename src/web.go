package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"

	"finux/src/account"
	"finux/src/budget"
	"finux/src/card"
	"finux/src/category"
	"finux/src/mcp"
	"finux/src/money"
	"finux/src/note"
	"finux/src/schedule"
	"finux/src/transaction"
	"finux/src/ui"

	"gorm.io/gorm"
)

// webPasswordVariable names the environment variable that holds the
// password of the web dashboard.
const webPasswordVariable = "FINUX_WEB_PASSWORD"

// webFiles holds the page of the web dashboard: HTML, CSS and JavaScript
// that need no other computer.
//
//go:embed web
var webFiles embed.FS

// webCardJSON is a credit card with all its bills, the oldest first.
type webCardJSON struct {
	cardJSON
	// CurrentBill is the period of the bill that is open today.
	CurrentBill string     `json:"current_bill"`
	Bills       []billJSON `json:"bills"`
}

// dueJSON is one thing that waits until the month ends: a bill of a
// credit card or an occurrence of a schedule.
type dueJSON struct {
	Date string `json:"date"`
	// Kind is bill or schedule. Code is the code of the credit card or
	// of the schedule.
	Kind  string `json:"kind"`
	Code  string `json:"code"`
	Title string `json:"title"`
	// Amount is below zero for money that goes out.
	Amount   cashJSON `json:"amount"`
	Currency string   `json:"currency"`
	// Status is overdue, today or upcoming.
	Status string `json:"status"`
	// OnCard is true for a schedule of a credit card: it goes to a bill
	// and takes no money from an account.
	OnCard bool   `json:"on_card"`
	Owner  string `json:"owner"`
}

type colorJSON struct {
	Key string `json:"key"`
	Hex string `json:"hex"`
}

// webDataJSON is all that the page shows. The page filters it.
type webDataJSON struct {
	Version string `json:"version"`
	Today   string `json:"today"`
	// MonthEnd is the last day of the month of today: Dues go up to it.
	MonthEnd string `json:"month_end"`
	// Currencies tells how to write an amount of each currency.
	Currencies []money.Layout `json:"currencies"`
	// Colors gives the hex value of each color name of an account or a
	// credit card.
	Colors       []colorJSON       `json:"colors"`
	Accounts     []accountJSON     `json:"accounts"`
	Categories   []categoryJSON    `json:"categories"`
	CreditCards  []webCardJSON     `json:"credit_cards"`
	Budgets      []budgetJSON      `json:"budgets"`
	Goals        []goalJSON        `json:"goals"`
	Debts        []debtJSON        `json:"debts"`
	Schedules    []scheduleJSON    `json:"schedules"`
	Notes        []noteJSON        `json:"notes"`
	Dues         []dueJSON         `json:"dues"`
	Transactions []transactionJSON `json:"transactions"`
}

// dueStatus compares the date of something that waits with today.
func dueStatus(date, today string) string {
	switch {
	case date < today:
		return "overdue"
	case date == today:
		return "today"
	}
	return schedule.StatusUpcoming
}

// gatherWeb reads the data of the web dashboard. all adds the accounts
// and the credit cards of other persons.
func gatherWeb(db *gorm.DB, all bool) (webDataJSON, error) {
	now := today()
	data := webDataJSON{
		Version: version, Today: now, Currencies: money.Layouts(), Colors: []colorJSON{}, Accounts: []accountJSON{}, Categories: []categoryJSON{},
		CreditCards: []webCardJSON{}, Goals: []goalJSON{}, Schedules: []scheduleJSON{}, Dues: []dueJSON{},
	}
	resume := ui.Resume{Today: now, Month: now[:len("2006-01")], All: all}
	if err := gatherResume(db, &resume); err != nil {
		return data, err
	}
	data.MonthEnd = resume.ScheduledUntil
	for _, color := range account.Palette {
		data.Colors = append(data.Colors, colorJSON(color))
	}
	for _, current := range resume.Accounts {
		data.Accounts = append(data.Accounts, accountResult(current))
	}
	categories, err := category.NewStore(db).List()
	if err != nil {
		return data, err
	}
	for _, current := range categories {
		data.Categories = append(data.Categories, categoryResult(current))
	}
	cards := card.NewStore(db)
	for _, owner := range resume.Cards {
		result := webCardJSON{cardJSON: cardResult(owner), Bills: []billJSON{}}
		bills, err := cards.Bills(owner.ID)
		if err != nil {
			return data, err
		}
		for _, bill := range bills {
			result.Bills = append(result.Bills, billResult(owner, bill))
		}
		current, err := cards.Current(owner, now)
		if err != nil {
			return data, err
		}
		result.CurrentBill = current.Period
		data.CreditCards = append(data.CreditCards, result)
	}
	budgets, err := budget.NewStore(db).List(false, now)
	if err != nil {
		return data, err
	}
	if data.Budgets, err = newBudgetsCommand(db).results(budgets); err != nil {
		return data, err
	}
	for _, current := range resume.Goals {
		data.Goals = append(data.Goals, goalResult(current))
	}
	if data.Debts, err = debtResults(db, false, now); err != nil {
		return data, err
	}
	schedules, err := schedule.NewStore(db).List(false)
	if err != nil {
		return data, err
	}
	views, err := scheduleViews(db, schedules)
	if err != nil {
		return data, err
	}
	for _, view := range views {
		if all || view.Account.Mine() {
			data.Schedules = append(data.Schedules, scheduleResult(view))
		}
	}
	notes, err := note.NewStore(db).List(note.Filter{}, now)
	if err != nil {
		return data, err
	}
	if data.Notes, err = noteResults(db, notes); err != nil {
		return data, err
	}
	for _, pending := range resume.Bills {
		data.Dues = append(data.Dues, dueJSON{
			Date: pending.Bill.DueOn, Kind: "bill", Code: pending.Card.Code, Title: "Bill " + card.FormatPeriod(pending.Bill.Period),
			Amount: cash(-pending.Bill.Total(), pending.Card.Currency), Currency: pending.Card.Currency,
			Status: dueStatus(pending.Bill.DueOn, now), Owner: pending.Card.Owner,
		})
	}
	for _, occurrence := range resume.Scheduled {
		view := occurrence.View
		data.Dues = append(data.Dues, dueJSON{
			Date: occurrence.Date, Kind: "schedule", Code: view.Code, Title: view.Title,
			Amount: cash(view.Amount(), view.Account.Currency), Currency: view.Account.Currency,
			Status: dueStatus(occurrence.Date, now), OnCard: view.OnCard, Owner: view.Account.Owner,
		})
	}
	// Keep bills before schedules on the same day.
	slices.SortStableFunc(data.Dues, func(a, b dueJSON) int {
		return cmp.Compare(a.Date, b.Date)
	})
	transactions, err := transaction.NewStore(db).List(transaction.Filter{Mine: !all})
	if err != nil {
		return data, err
	}
	data.Transactions = transactionResults(transactions)
	return data, nil
}

// samePassword compares two passwords in constant time.
func samePassword(given, want string) bool {
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// webHandler serves the page of the web dashboard and its data. It only
// reads. With a password, the browser must send it. Without one, the
// server is on this computer only, and the handler refuses a request
// for another host name: a page of another site could use such a name
// to read the data.
func webHandler(password string) http.Handler {
	files, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	static := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		if password != "" {
			if _, given, ok := r.BasicAuth(); !ok || !samePassword(given, password) {
				header.Set("WWW-Authenticate", `Basic realm="Finux", charset="UTF-8"`)
				http.Error(w, "a password is necessary", http.StatusUnauthorized)
				return
			}
		} else {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil {
				host = r.Host
			}
			if !mcp.Loopback(host) {
				http.Error(w, "host not allowed: "+r.Host, http.StatusForbidden)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			header.Set("Allow", "GET, HEAD")
			http.Error(w, "the web dashboard only reads: use GET", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path != "/api/data" {
			// The browser asks again each time, so a new version of Finux
			// shows its new page.
			header.Set("Cache-Control", "no-cache")
			static.ServeHTTP(w, r)
			return
		}
		header.Set("Cache-Control", "no-store")
		db, err := openReady()
		if err != nil {
			http.Error(w, agentError(err).Error(), http.StatusServiceUnavailable)
			return
		}
		defer closeDatabase(db)
		data, err := gatherWeb(db, r.URL.Query().Get("include_others") == "1")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		header.Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(data)
	})
}

// serveWeb serves the web dashboard on the address until ctx ends.
func serveWeb(ctx context.Context, address string, log func(format string, values ...any)) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid address %q: use host:port, for example 127.0.0.1:8780", address)
	}
	password := os.Getenv(webPasswordVariable)
	if password == "" && !mcp.Loopback(host) {
		return fmt.Errorf("other computers can reach the address %s: set a password in the %s environment variable", address, webPasswordVariable)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	protection := "no password"
	if password != "" {
		protection = "password from " + webPasswordVariable
	}
	log("Finux web dashboard listens on http://%s/ (%s)", listener.Addr(), protection)
	return serveUntil(ctx, listener, webHandler(password))
}
