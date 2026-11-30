package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"finux/src/account"
	"finux/src/card"
	"finux/src/category"
	"finux/src/money"
	"finux/src/schedule"
)

const (
	// dashboardMinWidth and dashboardMinHeight are the size of the
	// smallest terminal that shows the dashboard.
	dashboardMinWidth  = 72
	dashboardMinHeight = 20
	// dashboardPanels is the number of panels: two columns of three.
	dashboardPanels = 6
	dashboardKeys   = "1-6 panel  ↑↓ scroll  ←→ month  t today  c currency  r reload  q quit"
)

// Dashboard is the screen that 'finux' opens without a command: six
// panels with the month, the accounts, the top expenses, what is to
// pay, the budgets and the goals, and the credit cards and the notes.
// It shows one currency at a time and it changes no data.
type Dashboard struct {
	resume Resume
	// load reads the resume of a month, as YYYY-MM.
	load func(month string) (Resume, error)
	// currencies holds the currencies of the resume, and currency is
	// the one on the screen.
	currencies []string
	currency   string
	// focus is the panel that scrolls, from 0. offsets holds the first
	// line that each panel shows.
	focus         int
	offsets       [dashboardPanels]int
	width, height int
	// err is the error of the last load.
	err error
}

// dashboardLoaded is the result of a load.
type dashboardLoaded struct {
	resume Resume
	err    error
}

// NewDashboard makes the dashboard of a resume. It starts on the
// currency that has the most accounts.
func NewDashboard(resume Resume, load func(month string) (Resume, error)) Dashboard {
	d := Dashboard{resume: resume, load: load, currencies: resume.currencies()}
	count := map[string]int{}
	for _, current := range resume.Accounts {
		count[current.Currency]++
	}
	for _, currency := range d.currencies {
		if d.currency == "" || count[currency] > count[d.currency] {
			d.currency = currency
		}
	}
	return d
}

// currencies returns the currencies of the resume: the ones of the
// accounts first, in the order they show.
func (r Resume) currencies() []string {
	var all []string
	add := func(currency string) {
		if currency != "" && !slices.Contains(all, currency) {
			all = append(all, currency)
		}
	}
	for _, current := range r.Accounts {
		add(current.Currency)
	}
	for _, current := range r.Cards {
		add(current.Currency)
	}
	for _, current := range r.Flows {
		add(current.Currency)
	}
	for _, current := range r.Bills {
		add(current.Card.Currency)
	}
	for _, current := range r.Scheduled {
		add(current.View.Account.Currency)
	}
	for _, current := range r.Budgets {
		add(current.Currency)
	}
	for _, current := range r.Goals {
		add(current.Currency)
	}
	return all
}

func (d Dashboard) Init() tea.Cmd { return nil }

// read returns the command that loads a month.
func (d Dashboard) read(month string) tea.Cmd {
	return func() tea.Msg {
		resume, err := d.load(month)
		return dashboardLoaded{resume: resume, err: err}
	}
}

// shift returns the month that is a number of months after the month of
// the dashboard.
func (d Dashboard) shift(months int) string {
	current, err := time.Parse("2006-01", d.resume.Month)
	if err != nil {
		return d.resume.Month
	}
	return current.AddDate(0, months, 0).Format("2006-01")
}

func (d Dashboard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.width, d.height = msg.Width, msg.Height
	case dashboardLoaded:
		if d.err = msg.err; msg.err != nil {
			return d, nil
		}
		d.resume, d.currencies, d.offsets = msg.resume, msg.resume.currencies(), [dashboardPanels]int{}
		if !slices.Contains(d.currencies, d.currency) {
			d.currency = NewDashboard(d.resume, nil).currency
		}
	case tea.KeyPressMsg:
		switch key := msg.String(); key {
		case "q", "esc", "ctrl+c":
			return d, tea.Quit
		case "1", "2", "3", "4", "5", "6":
			d.focus = int(key[0] - '1')
		case "tab":
			d.focus = (d.focus + 1) % dashboardPanels
		case "shift+tab":
			d.focus = (d.focus + dashboardPanels - 1) % dashboardPanels
		case "up", "k":
			d.offsets[d.focus] = max(d.offsets[d.focus]-1, 0)
		case "down", "j":
			d.offsets[d.focus] = min(d.offsets[d.focus]+1, d.lastOffset(d.focus))
		case "left", "h":
			return d, d.read(d.shift(-1))
		case "right", "l":
			return d, d.read(d.shift(1))
		case "t":
			return d, d.read(d.resume.Today[:len("2006-01")])
		case "r":
			return d, d.read(d.resume.Month)
		case "c":
			if len(d.currencies) > 1 {
				d.currency = d.currencies[(slices.Index(d.currencies, d.currency)+1)%len(d.currencies)]
				d.offsets = [dashboardPanels]int{}
			}
		}
	}
	return d, nil
}

// dashboardPanel is the content of one panel: the lines that scroll and
// the lines that stay at its end.
type dashboardPanel struct {
	title       string
	lines, foot []string
}

// size returns the width and the height of a panel with its border. The
// panels are in two columns and three rows, below the line of the title
// and above the line of the keys.
func (d Dashboard) size(panel int) (width, height int) {
	width = d.width / 2
	if panel%2 == 1 {
		width = d.width - width
	}
	body := d.height - 2
	height = body / 3
	if panel/2 == 2 {
		height = body - 2*height
	}
	return width, height
}

// panel returns the content of a panel for its width.
func (d Dashboard) panel(panel int) dashboardPanel {
	width, _ := d.size(panel)
	inner := width - 4
	switch panel {
	case 0:
		return d.monthPanel(inner)
	case 1:
		return d.accountsPanel(inner)
	case 2:
		return d.expensesPanel(inner)
	case 3:
		return d.payPanel(inner)
	case 4:
		return d.progressPanel(inner)
	}
	return d.cardsPanel(inner)
}

// lastOffset returns the largest offset of a panel: the one that shows
// its last line.
func (d Dashboard) lastOffset(panel int) int {
	_, height := d.size(panel)
	content := d.panel(panel)
	return max(len(content.lines)-(height-2-len(content.foot)), 0)
}

// spread puts left at the start and right at the end of a line.
func spread(left, right string, width int) string {
	return left + strings.Repeat(" ", max(1, width-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

// column makes text a column of a fixed width.
func column(text string, width int) string {
	text = cut(text, width)
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

// meter draws a bar of a size that is full at 100 percent.
func meter(percent, size int, tint string) string {
	filled := min(max(percent, 0), 100) * size / 100
	if percent > 0 && filled == 0 {
		filled = 1
	}
	return paint(tint, strings.Repeat("█", filled)) + styleDim.Render(strings.Repeat("░", size-filled))
}

// sparkline draws one block for each value. The largest value is a full
// block.
func sparkline(values []int64) string {
	const blocks = "▁▂▃▄▅▆▇█"
	top := slices.Max(append([]int64{0}, values...))
	var out strings.Builder
	for _, value := range values {
		level := 0
		if top > 0 && value > 0 {
			level = int(value * 7 / top)
		}
		out.WriteString(string([]rune(blocks)[level]))
	}
	return out.String()
}

// days returns the number of days of the month that the chart shows:
// up to today in the month of today.
func (r Resume) days() int {
	if r.current() {
		return r.Days
	}
	first, err := time.Parse("2006-01", r.Month)
	if err != nil || r.Days == 0 {
		return 0
	}
	return first.AddDate(0, 1, -1).Day()
}

// flow returns the incomes and the expenses of the currency.
func (d Dashboard) flow() (ResumeFlow, bool) {
	for _, flow := range d.resume.Flows {
		if flow.Currency == d.currency {
			return flow, true
		}
	}
	return ResumeFlow{Currency: d.currency}, false
}

func (d Dashboard) format(amount int64) string { return money.Format(amount, d.currency) }

func (d Dashboard) monthPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Month"}
	flow, ok := d.flow()
	if !ok {
		panel.lines = []string{styleDim.Render(noFlows)}
		return panel
	}
	tint := colorIncome
	if flow.Net() < 0 {
		tint = colorExpense
	}
	panel.lines = []string{
		spread(paint(colorIncome, "▲")+" Income", d.format(flow.Income), inner),
		spread(paint(colorExpense, "▼")+" Expenses", d.format(flow.Expenses), inner),
		spread(styleBold.Render("  Net"), styleBold.Foreground(lipgloss.Color(tint)).Render(d.format(flow.Net())), inner),
	}
	if d.resume.Days == 0 {
		return panel
	}
	perDay := d.format(flow.Expenses/int64(d.resume.Days)) + " /day"
	// The chart shows the last days when the panel has no room for all.
	days := flow.Daily[:d.resume.days()]
	if room := inner - lipgloss.Width(perDay) - 2; len(days) > room {
		days = days[len(days)-max(room, 0):]
	}
	panel.lines = append(panel.lines, spread(paint(colorExpense, sparkline(days)), styleDim.Render(perDay), inner))
	return panel
}

func (d Dashboard) accountsPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Accounts"}
	// The accounts of the currency come first.
	accounts := slices.Clone(d.resume.Accounts)
	slices.SortStableFunc(accounts, func(a, b account.Account) int {
		return cmp.Compare(b2i(a.Currency != d.currency), b2i(b.Currency != d.currency))
	})
	var total int64
	for _, current := range accounts {
		balance := money.Format(current.Balance(), current.Currency)
		name := column(current.Code, 5) + "  " + cut(current.Name, max(inner-2-5-2-2-lipgloss.Width(balance), 0))
		switch {
		case current.Currency != d.currency:
			name, balance = styleDim.Render(name), styleDim.Render(balance)
		case current.Balance() < 0:
			balance = styleError.Render(balance)
		}
		if current.Currency == d.currency {
			total += current.Balance()
		}
		panel.lines = append(panel.lines, spread(swatch(current.Color, "●")+" "+name, balance, inner))
	}
	if len(accounts) == 0 {
		panel.lines = []string{styleDim.Render("No accounts.")}
		return panel
	}
	panel.foot = []string{spread(styleDim.Render("  Total "+d.currency), styleBold.Render(d.format(total)), inner)}
	return panel
}

func b2i(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (d Dashboard) expensesPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Top expenses"}
	flow, _ := d.flow()
	if len(flow.Categories) == 0 {
		panel.lines = []string{styleDim.Render("No expenses in this month.")}
		return panel
	}
	amountWidth := 0
	for _, spent := range flow.Categories {
		amountWidth = max(amountWidth, lipgloss.Width(d.format(spent.Amount)))
	}
	// A line is: dot, code, name, bar, percent and amount. The name
	// takes the room that the others leave.
	room := inner - 2 - 5 - 2 - 1 - 4 - 2 - amountWidth
	barWidth := min(max(room/2, 4), 20)
	nameWidth := room - barWidth - 2
	for _, spent := range flow.Categories {
		dot, _ := category.ColorByKey(spent.Category.Color)
		share := flow.percent(spent.Amount)
		left := paint(dot.Hex, "●") + " " + column(spent.Category.Code, 5) + "  "
		if nameWidth >= 6 {
			left += column(spent.Category.Name, nameWidth) + "  "
		}
		left += meter(share, barWidth, colorExpense) + " " + styleDim.Render(fmt.Sprintf("%3d%%", share))
		panel.lines = append(panel.lines, spread(left, d.format(spent.Amount), inner))
	}
	return panel
}

// dashboardDue is a line of the panel of what is to pay: a bill of a
// credit card or an occurrence of a schedule.
type dashboardDue struct {
	date, code, title string
	// amount is negative for what the user pays.
	amount int64
	// late tells that the date passed, and today that it is today.
	late, today bool
}

func (d Dashboard) payPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "To pay"}
	var rows []dashboardDue
	for _, pending := range d.resume.Bills {
		if pending.Card.Currency != d.currency {
			continue
		}
		rows = append(rows, dashboardDue{
			date: pending.Bill.DueOn, code: pending.Card.Code, title: "bill " + card.FormatPeriod(pending.Bill.Period) + ownerMark(pending.Card.Owner),
			amount: -pending.Bill.Total(), late: pending.Bill.StatusOn(d.resume.Today) == card.StatusLate, today: pending.Bill.DueOn == d.resume.Today,
		})
	}
	for _, occurrence := range d.resume.Scheduled {
		if occurrence.View.Account.Currency != d.currency {
			continue
		}
		status := occurrence.status(d.resume.Today)
		rows = append(rows, dashboardDue{
			date: occurrence.Date, code: occurrence.View.Code, title: occurrence.View.Title,
			amount: occurrence.View.Amount(), late: status == "overdue", today: status == "today",
		})
	}
	if len(rows) == 0 {
		panel.lines = []string{styleDim.Render("Nothing to pay.")}
		return panel
	}
	slices.SortStableFunc(rows, func(a, b dashboardDue) int { return cmp.Compare(a.date, b.date) })
	var pay, receive int64
	for _, row := range rows {
		mark, date := " ", styleDim.Render(row.date[8:]+"/"+row.date[5:7])
		switch {
		case row.late:
			mark, date = paint(colorExpense, "!"), paint(colorExpense, row.date[8:]+"/"+row.date[5:7])
		case row.today:
			mark, date = paint(colorWarning, "•"), paint(colorWarning, row.date[8:]+"/"+row.date[5:7])
		}
		kind, amount := schedule.Expense, d.format(-row.amount)
		if row.amount > 0 {
			kind, amount = schedule.Income, d.format(row.amount)
			receive += row.amount
		} else {
			pay -= row.amount
		}
		left := mark + " " + date + "  " + column(row.code, 5) + "  "
		left += cut(row.title, max(inner-lipgloss.Width(left)-2-lipgloss.Width(amount), 0))
		panel.lines = append(panel.lines, spread(left, typeStyle(kind).Render(amount), inner))
	}
	panel.foot = []string{spread(styleDim.Render("  To pay"), styleBold.Render(d.format(pay)), inner)}
	if receive > 0 {
		panel.foot = append(panel.foot, spread(styleDim.Render("  To receive"), paint(colorIncome, d.format(receive)), inner))
	}
	return panel
}

// progressRow is the line of a budget, a goal or a credit card: a code,
// a bar, a percentage and "amount of total".
type progressRow struct {
	dot, tint, code string
	percent         int
	amount, total   int64
}

// progressLines renders rows with bars of one width, so that the
// percentages are in one column. Without room for "amount of total",
// the lines show the amount only.
func (d Dashboard) progressLines(inner int, rows []progressRow) []string {
	// fixed is the dot, the code, the percentage and the spaces.
	const fixed, minBar, maxBar = 2 + 5 + 2 + 1 + 4 + 2, 4, 20
	right := func(row progressRow, full bool) string {
		if !full {
			return d.format(row.amount)
		}
		return d.format(row.amount) + styleDim.Render(" of "+d.format(row.total))
	}
	width := func(full bool) (most int) {
		for _, row := range rows {
			most = max(most, lipgloss.Width(right(row, full)))
		}
		return most
	}
	full := fixed+minBar+width(true) <= inner
	barWidth := min(max(inner-fixed-width(full), minBar), maxBar)
	lines := make([]string, len(rows))
	for i, row := range rows {
		left := row.dot + " " + column(row.code, 5) + "  " + meter(row.percent, barWidth, row.tint) + " " + paint(row.tint, fmt.Sprintf("%3d%%", row.percent))
		lines[i] = spread(left, right(row, full), inner)
	}
	return lines
}

func (d Dashboard) progressPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Budgets & goals"}
	var rows []progressRow
	for _, current := range d.resume.Budgets {
		if current.Currency != d.currency {
			continue
		}
		tint, usage := budgetColor(current.Status(d.resume.Today)), budgetUsage(current, d.resume.Today)
		rows = append(rows, progressRow{paint(tint, "●"), tint, current.Code, usage.Percent(), usage.Spent, usage.Available()})
	}
	for _, current := range d.resume.Goals {
		if current.Currency != d.currency {
			continue
		}
		tint := goalColor(current.Status(d.resume.Today))
		rows = append(rows, progressRow{paint(tint, "◆"), tint, current.Code, current.Percent(), current.Progress(), current.Target})
	}
	if len(rows) == 0 {
		panel.lines = []string{styleDim.Render("No budgets or goals in " + d.currency + ".")}
		return panel
	}
	panel.lines, panel.foot = d.progressLines(inner, rows), []string{styleDim.Render("● budget  ◆ goal")}
	return panel
}

func (d Dashboard) cardsPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Cards & notes"}
	var rows []progressRow
	for _, current := range d.resume.Cards {
		if current.Currency != d.currency {
			continue
		}
		percent := 0
		if current.Limit > 0 {
			percent = int(current.Used * 100 / current.Limit)
		}
		tint := colorIncome
		switch {
		case percent >= 90:
			tint = colorExpense
		case percent >= 70:
			tint = colorWarning
		}
		rows = append(rows, progressRow{swatch(current.Color, "●"), tint, current.Code, percent, current.Used, current.Limit})
	}
	panel.lines = d.progressLines(inner, rows)
	for _, current := range d.resume.Notes {
		date := noteRemind(current)
		if len(date) == len("02/01/2006") {
			date = date[:len("02/01")]
		}
		tint := noteColor(current.Status(d.resume.Today))
		panel.lines = append(panel.lines, spread(paint(tint, "•")+" "+cut(current.Title, max(inner-2-2-lipgloss.Width(date), 0)), paint(tint, date), inner))
	}
	if len(panel.lines) == 0 {
		panel.lines = []string{styleDim.Render("No credit cards or notes.")}
	}
	return panel
}

// fit makes a line exactly a width wide.
func fit(line string, width int) string {
	if lipgloss.Width(line) > width {
		line = lipgloss.NewStyle().MaxWidth(width).Render(line)
	}
	return line + strings.Repeat(" ", max(width-lipgloss.Width(line), 0))
}

// box draws a panel with its border. The title is in the first line of
// the border. When the panel has more lines than it shows, the last
// line of the border tells which ones are on the screen.
func (d Dashboard) box(panel int) []string {
	width, height := d.size(panel)
	content := d.panel(panel)
	border, title := styleDim, styleBold
	if panel == d.focus {
		border, title = styleAccent, styleTitle
	}
	label := fmt.Sprintf("[%d] %s", panel+1, content.title)
	out := []string{border.Render("╭─") + title.Render(label) + border.Render(" "+strings.Repeat("─", max(width-4-lipgloss.Width(label), 0))+"╮")}

	visible := height - 2 - len(content.foot)
	offset := min(d.offsets[panel], max(len(content.lines)-visible, 0))
	shown := content.lines[offset:min(offset+visible, len(content.lines))]
	for range visible - len(shown) {
		shown = append(shown, "")
	}
	for _, line := range append(shown, content.foot...) {
		out = append(out, border.Render("│")+" "+fit(line, width-4)+" "+border.Render("│"))
	}

	position := ""
	if len(content.lines) > visible {
		position = fmt.Sprintf(" %d-%d of %d ", offset+1, offset+visible, len(content.lines))
	}
	return append(out, border.Render("╰"+strings.Repeat("─", max(width-3-lipgloss.Width(position), 0))+position+"─╯"))
}

func (d Dashboard) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	if d.width == 0 || d.height == 0 {
		return view
	}
	if d.width < dashboardMinWidth || d.height < dashboardMinHeight {
		view.SetContent(fmt.Sprintf("The terminal is too small for the dashboard: it needs %d columns and %d lines.\nPress q to quit.", dashboardMinWidth, dashboardMinHeight))
		return view
	}

	badge := styleBold.Padding(0, 1).Foreground(lipgloss.Color("#000000")).Background(colorAccent).Render("FINUX")
	left := badge + "  " + styleBold.Render(monthName(d.resume.Month))
	if d.resume.current() {
		left += styleDim.Render("  ·  " + d.resume.day())
	}
	var currencies []string
	for _, currency := range d.currencies {
		if currency == d.currency {
			currencies = append(currencies, styleTitle.Render(currency))
		} else {
			currencies = append(currencies, styleDim.Render(currency))
		}
	}
	lines := []string{fit(spread(left, strings.Join(currencies, " ")+" ", d.width), d.width)}

	for row := range dashboardPanels / 2 {
		first, second := d.box(2*row), d.box(2*row+1)
		for i := range first {
			lines = append(lines, first[i]+second[i])
		}
	}

	keys := styleDim.Render(" " + cut(dashboardKeys, d.width-2))
	if d.err != nil {
		keys = styleError.Render(" " + cut("Error: "+d.err.Error(), d.width-2))
	}
	view.SetContent(strings.Join(append(lines, fit(keys, d.width)), "\n"))
	return view
}
