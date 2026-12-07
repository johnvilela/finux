package main

import (
	"context"
	"fmt"
	"html"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"finux/src/card"
	"finux/src/money"
	"finux/src/telegram"
	"finux/src/transaction"
	"finux/src/ui"
)

// reportPages holds complete HTML messages. Page boundaries never cut a record or an HTML tag.
type reportPages []string

func (pages *reportPages) section(title string, rows []string) {
	const perPage = 5
	for start := 0; start < len(rows); {
		end := start + 1
		size, lines := len(rows[start]), strings.Count(rows[start], "\n")+1
		for end < len(rows) && end-start < perPage {
			size += len(rows[end]) + 2
			lines += strings.Count(rows[end], "\n") + 2
			if size > phonePage || lines > 22 {
				break
			}
			end++
		}
		heading := "<b>" + html.EscapeString(title) + "</b>"
		if start > 0 || end < len(rows) {
			heading += fmt.Sprintf(" · %d–%d of %d", start+1, end, len(rows))
		}
		*pages = append(*pages, heading+"\n\n"+strings.Join(rows[start:end], "\n\n"))
		start = end
	}
}

func (pages *reportPages) transactions(views []transaction.View, notices string) {
	var entries []string
	for _, v := range views {
		title := strings.TrimSpace(v.Title + " " + v.Installment())
		fields := []string{transaction.FormatDate(v.Date), v.Category.Name, v.Account.Code}
		if v.Virtual {
			fields = append(fields, "virtual card")
		}
		if v.OutsideLimit() {
			fields = append(fields, "off limit: "+v.LimitMode())
		}
		entries = append(entries, fmt.Sprintf("<b>%s</b> · %s\n%s · #%d", html.EscapeString(title), html.EscapeString(money.Format(v.Amount, v.Account.Currency)), html.EscapeString(strings.Join(fields, " · ")), v.ID))
	}
	pages.section("Transactions", entries)
	if notices != "" {
		(*pages)[0] += "\n\n" + html.EscapeString(strings.TrimSpace(chatText(notices)))
	}
}

func ownerName(name, owner string) string {
	if owner != "" {
		return name + " (" + owner + ")"
	}
	return name
}

func (pages *reportPages) cards(cards []card.Card) {
	var entries []string
	for _, c := range cards {
		name := ownerName(c.Name, c.Owner)
		if c.Archived() {
			name += " (archived)"
		}
		line := fmt.Sprintf("Available  %s\nUsed  %s\nLimit  %s\nCloses on day %d · Due on day %d", money.Format(c.Available(), c.Currency), money.Format(c.Used, c.Currency), money.Format(c.Limit, c.Currency), c.ClosingDay, c.DueDay)
		entries = append(entries, "<b>"+html.EscapeString(name)+"</b> · "+html.EscapeString(c.Code)+"\n"+html.EscapeString(line))
	}
	pages.section("Credit cards", entries)
}

func (pages *reportPages) bills(c card.Card, bills []card.Bill) {
	var entries []string
	for _, b := range bills {
		entries = append(entries, html.EscapeString(fmt.Sprintf("%s · %s\nTotal %s · Paid %s\nCloses %s · Due %s", card.FormatPeriod(b.Period), b.StatusOn(today()), money.Format(b.Total(), c.Currency), money.Format(b.Paid, c.Currency), transaction.FormatDate(b.ClosesOn), transaction.FormatDate(b.DueOn))))
	}
	pages.section(c.Code+" bills", entries)
}

func resumeReport(r ui.Resume) reportPages {
	month, _ := time.Parse("2006-01", r.Month)
	summary := []string{"<b>" + month.Format("January 2006") + "</b>\nAs of " + transaction.FormatDate(r.Today)}
	for _, f := range r.Flows {
		format := func(n int64) string { return money.Format(n, f.Currency) }
		flow := fmt.Sprintf("%s\nIncome  %s\nExpenses  %s\nNet  %s", f.Currency, format(f.Income), format(f.Expenses), format(f.Net()))
		if r.Days > 0 {
			flow += "\nSpent per day  " + format(f.Expenses/int64(r.Days))
		}
		if len(f.Categories) > 0 {
			top := f.Categories[0]
			flow += "\nTop expense  " + top.Category.Name + " · " + format(top.Amount)
		}
		summary = append(summary, html.EscapeString(flow))
	}
	if len(r.Flows) == 0 {
		summary = append(summary, "No income or expenses this month.")
	}
	totals := map[string]int64{}
	var accounts, schedules, bills, notes, goals, budgets []string
	for _, a := range r.Accounts {
		totals[a.Currency] += a.Balance()
		accounts = append(accounts, html.EscapeString(ownerName(a.Name, a.Owner)+" · "+money.Format(a.Balance(), a.Currency)))
	}
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		summary = append(summary, html.EscapeString("Balance "+currency+"  "+money.Format(totals[currency], currency)))
	}
	scheduledChange := map[string]int64{}
	for _, s := range r.Scheduled {
		v := s.View
		if !v.OnCard {
			scheduledChange[v.Account.Currency] += v.Amount()
		}
		status := "Due"
		if s.Date < r.Today {
			status = "Overdue"
		}
		schedules = append(schedules, html.EscapeString(fmt.Sprintf("%s · %s\n%s %s · %s", v.Title, money.Format(v.Amount(), v.Account.Currency), status, transaction.FormatDate(s.Date), v.Place())))
	}
	for _, currency := range slices.Sorted(maps.Keys(scheduledChange)) {
		schedules = append(schedules, html.EscapeString("Balance after schedules · "+currency+" "+money.Format(totals[currency]+scheduledChange[currency], currency)))
	}
	for _, b := range r.Bills {
		bills = append(bills, html.EscapeString(fmt.Sprintf("%s · %s\n%s · Due %s · %s", ownerName(b.Card.Code, b.Card.Owner), card.FormatPeriod(b.Bill.Period), b.Bill.StatusOn(r.Today), transaction.FormatDate(b.Bill.DueOn), money.Format(b.Bill.Total()-b.Bill.Paid, b.Card.Currency))))
	}
	if len(schedules) > 0 {
		summary = append(summary, "<b>Next scheduled item</b>\n"+schedules[0])
	}
	if len(bills) > 0 {
		summary = append(summary, "<b>Next card bill</b>\n"+bills[0])
	}
	for _, n := range r.Notes {
		notes = append(notes, html.EscapeString(n.Title+" · "+transaction.FormatDate(n.RemindOn)))
	}
	if len(notes) > 0 {
		summary = append(summary, "<b>Reminder</b>\n"+notes[0])
	}
	summary = append(summary, "/rs for details · /tx for transactions")
	pages := reportPages{strings.Join(summary, "\n\n")}
	for _, f := range r.Flows {
		var rows []string
		for _, c := range f.Categories {
			rows = append(rows, html.EscapeString(c.Category.Name+" · "+money.Format(c.Amount, f.Currency)))
		}
		pages.section("Expenses · "+f.Currency, rows)
	}
	for _, b := range r.Budgets {
		if u, ok := b.Current(r.Today); ok {
			budgets = append(budgets, html.EscapeString(fmt.Sprintf("%s · %s\nSpent %s of %s (%d%%)", b.Title, b.Status(r.Today), money.Format(u.Spent, b.Currency), money.Format(u.Available(), b.Currency), u.Percent())))
		}
	}
	for _, g := range r.Goals {
		goals = append(goals, html.EscapeString(fmt.Sprintf("%s · %s\n%s of %s (%d%%)", g.Title, g.Status(r.Today), money.Format(g.Progress(), g.Currency), money.Format(g.Target, g.Currency), g.Percent())))
	}
	pages.section("Accounts", accounts)
	pages.section("Scheduled through "+transaction.FormatDate(r.ScheduledUntil), schedules)
	pages.section("Bills to pay", bills)
	pages.section("Reminders", notes)
	pages.section("Budgets", budgets)
	pages.section("Goals", goals)
	return pages
}

// Keep the newest paged response per chat. A button can only browse its original snapshot.
type chatPages struct {
	key   string
	pages reportPages
}

func (r chatPages) keyboard(page int) [][]telegram.Button {
	var row []telegram.Button
	button := func(label string, index int) {
		row = append(row, telegram.Button{Text: label, Data: fmt.Sprintf("page:%s:%d", r.key, index)})
	}
	if page > 0 {
		button("Previous", page-1)
	}
	if page+1 < len(r.pages) {
		button("Next", page+1)
	}
	if len(row) == 0 {
		return nil
	}
	return [][]telegram.Button{row}
}

func (b *bot) sendPages(ctx context.Context, chat int64, pages reportPages) {
	if len(pages) == 1 {
		b.send(ctx, chat, pages[0])
		return
	}
	r := chatPages{key: strconv.FormatInt(time.Now().UnixNano(), 36), pages: pages}
	b.reportsLock.Lock()
	b.reports[chat] = r
	b.reportsLock.Unlock()
	b.send(ctx, chat, pages[0], r.keyboard(0)...)
}

func (b *bot) turnPage(ctx context.Context, press *telegram.Callback, data string) {
	chat := press.Message.Chat.ID
	if press.From.ID != chat {
		return
	}
	key, number, _ := strings.Cut(data, ":")
	b.reportsLock.Lock()
	r, ok := b.reports[chat]
	b.reportsLock.Unlock()
	if !ok || key != r.key {
		b.send(ctx, chat, "This list has expired. Send the command again.")
		return
	}
	index, err := strconv.Atoi(number)
	if err != nil || index < 0 || index >= len(r.pages) {
		return
	}
	if err := b.client.EditMessage(ctx, chat, press.Message.ID, r.pages[index], r.keyboard(index)); err != nil && ctx.Err() == nil {
		b.log("Telegram: change report page: %v", err)
	}
}

// recordSink renders lists and related records using the same columns as the CLI.
func (io streams) recordSink() ui.RecordSink {
	if io.report == nil {
		return nil
	}
	return io.report.records
}

func (pages *reportPages) records(title string, headers []string, rows [][]string) {
	primary := slices.Index(headers, "TITLE")
	if primary < 0 {
		primary = slices.Index(headers, "NAME")
	}
	if primary < 0 {
		primary = 0
	}
	var entries []string
	for _, row := range rows {
		fields := []string{"<b>" + html.EscapeString(row[primary]) + "</b>"}
		for i, value := range row {
			if i == primary || value == "" || value == "-" {
				continue
			}
			label := headers[i]
			switch label {
			case "ID": // Keep the acronym.
			case "%":
				label = "Percent"
			default:
				label = label[:1] + strings.ToLower(label[1:])
			}
			value = strings.TrimSpace(value)
			if preview := []rune(value); len(preview) > 120 {
				value = string(preview[:119]) + "…"
			}
			fields = append(fields, label+": "+html.EscapeString(value))
		}
		entries = append(entries, strings.Join(fields, "\n"))
	}
	pages.section(title, entries)
}
