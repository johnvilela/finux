package ui

import (
	"cmp"
	"fmt"
	"regexp"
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
	// dashboardRow is the largest width of a line of a panel. A wider
	// line puts a value too far from its label.
	dashboardRow = 76
	// dashboardWide is the width from which the panels are in three
	// columns and not in two.
	dashboardWide = 150
	// dashboardChart is the smallest height of the chart, with its
	// border: three lines of bars, the axis and the days.
	dashboardChart = 7
	// dashboardChartMost is the largest height of the chart.
	dashboardChartMost = 14
	// dashboardRows is the number of rows that a long panel asks for.
	dashboardRows = 10
	dashboardKeys = "1-5 panel  ↑↓ row  ←→ month  t today  c currency  r reload  q quit"
)

// The panels with rows, in the order of their numbers.
const (
	panelExpenses = iota
	panelPay
	panelAccounts
	panelProgress
	panelCards
	dashboardPanels
)

// Dashboard is the screen that 'finux' opens without a command. It has
// a line of tiles with the numbers of the month and of today, panels
// with the top expenses, what is to pay, the accounts, the budgets and
// the goals, and the credit cards and the notes, and a chart of the
// expenses of each day. It shows one currency at a time and it changes
// no data.
type Dashboard struct {
	resume Resume
	// load reads the resume of a month, as YYYY-MM.
	load func(month string) (Resume, error)
	// currencies holds the currencies of the resume, and currency is
	// the one on the screen.
	currencies []string
	currency   string
	// focus is the panel that has the cursor: its position in the
	// panels on the screen. cursors holds the row of the cursor of each
	// panel and offsets the first row that each panel shows.
	focus            int
	cursors, offsets [dashboardPanels]int
	width, height    int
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

// reset puts the cursors on the first rows.
func (d *Dashboard) reset() {
	d.focus, d.cursors, d.offsets = 0, [dashboardPanels]int{}, [dashboardPanels]int{}
}

func (d Dashboard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.width, d.height = msg.Width, msg.Height
	case dashboardLoaded:
		if d.err = msg.err; msg.err != nil {
			return d, nil
		}
		d.resume, d.currencies = msg.resume, msg.resume.currencies()
		if !slices.Contains(d.currencies, d.currency) {
			d.currency = NewDashboard(d.resume, nil).currency
		}
		d.reset()
	case tea.KeyPressMsg:
		switch key := msg.String(); key {
		case "q", "esc", "ctrl+c":
			return d, tea.Quit
		case "1", "2", "3", "4", "5":
			if panel := int(key[0] - '1'); panel < len(d.shown()) {
				d.focus = panel
			}
		case "tab":
			d.focus = (d.focus + 1) % len(d.shown())
		case "shift+tab":
			d.focus = (d.focus + len(d.shown()) - 1) % len(d.shown())
		case "up", "k":
			d.move(-1)
		case "down", "j":
			d.move(1)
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
				d.reset()
			}
		}
	}
	return d, nil
}

// move moves the cursor of the panel that has the focus by a number of
// rows, and scrolls the panel so that the cursor stays on the screen.
func (d *Dashboard) move(rows int) {
	if d.width < dashboardMinWidth || d.height < dashboardMinHeight {
		return
	}
	box := d.layout().boxes[d.focus]
	if !box.content.rows {
		return
	}
	kind := box.kind
	d.cursors[kind] = min(max(d.cursors[kind]+rows, 0), len(box.content.lines)-1)
	visible := box.visible()
	d.offsets[kind] = min(max(d.offsets[kind], d.cursors[kind]-visible+1), d.cursors[kind])
}

// dashboardPanel is the content of one panel: the lines that scroll and
// the lines that stay at its end.
type dashboardPanel struct {
	title       string
	lines, foot []string
	// rows tells that the lines are records, so one has the cursor. It
	// is false for the text of an empty panel.
	rows bool
}

// dashboardBox is a panel with its place on the screen.
type dashboardBox struct {
	// kind is the panel, and column its column, from 0.
	kind, column  int
	width, height int
	content       dashboardPanel
}

// feet returns the lines that stay at the end of the box. A box that is
// too short for them and one row drops the last ones.
func (b dashboardBox) feet() []string {
	return b.content.foot[:min(len(b.content.foot), max(b.height-3, 0))]
}

// visible returns the number of rows that the box shows.
func (b dashboardBox) visible() int { return max(b.height-2-len(b.feet()), 0) }

// dashboardLayout holds the sizes of the parts of the screen.
type dashboardLayout struct {
	// tilesPerRow is 6 or 3, and tall tells that a tile has a second
	// line of text.
	tilesPerRow int
	tall        bool
	// boxes holds the panels on the screen, in the order of their
	// numbers. chart is the height of the chart, or 0 without room.
	boxes   []dashboardBox
	chart   int
	columns int
}

// tilesHeight returns the lines that the tiles take.
func (l dashboardLayout) tilesHeight() int {
	height := 3
	if l.tall {
		height = 4
	}
	return height * (6 / l.tilesPerRow)
}

// shown returns the panels on the screen, in the order of their
// numbers. A panel of budgets and goals, or of credit cards and notes,
// that has nothing in the currency is not on the screen.
func (d Dashboard) shown() []int {
	kinds := []int{panelExpenses, panelPay, panelAccounts}
	if len(d.progressRows()) > 0 {
		kinds = append(kinds, panelProgress)
	}
	if len(d.cardRows()) > 0 || len(d.resume.Notes) > 0 {
		kinds = append(kinds, panelCards)
	}
	return kinds
}

// divide gives a height to each panel of a column, in three steps. Each
// panel has three lines or more. Then each one grows up to what it asks
// for (want), and then up to what all its content needs (full). The
// last panel takes the lines that are left.
func divide(want, full []int, total int) []int {
	got := make([]int, len(want))
	left := total
	for i := range got {
		got[i] = 3
		left -= 3
	}
	for _, limit := range [][]int{want, full} {
		for grew := true; grew && left > 0; {
			grew = false
			for i := range got {
				if left > 0 && got[i] < limit[i] {
					got[i]++
					left--
					grew = true
				}
			}
		}
	}
	if len(got) > 0 && left > 0 {
		got[len(got)-1] += left
	}
	return got
}

// layout returns the sizes of the tiles, the panels and the chart for
// the size of the terminal.
func (d Dashboard) layout() dashboardLayout {
	layout := dashboardLayout{tilesPerRow: 6}
	if d.width/6 < 22 {
		layout.tilesPerRow = 3
	}
	// The second line of a tile needs a terminal that is not short.
	layout.tall = d.height-2-4*(6/layout.tilesPerRow) >= 22
	body := d.height - 2 - layout.tilesHeight()

	// A wide terminal has three columns of panels, so that a value
	// stays near its label. A panel goes to the column that is the
	// shortest, so that the columns have about the same height. A long
	// panel asks for dashboardRows rows: the others scroll.
	count := 2
	if d.width >= dashboardWide {
		count = 3
	}
	want, full, asked := make([][]int, count), make([][]int, count), make([]int, count)
	for _, kind := range d.shown() {
		side := 0
		for other := range asked {
			if asked[other] < asked[side] {
				side = other
			}
		}
		box := dashboardBox{kind: kind, column: side, width: d.width / count}
		if side < d.width%count {
			box.width++
		}
		box.content = d.panel(kind, min(box.width-4, dashboardRow))
		layout.boxes = append(layout.boxes, box)
		feet := len(box.content.foot) + 2
		want[side] = append(want[side], min(len(box.content.lines), dashboardRows)+feet)
		full[side] = append(full[side], len(box.content.lines)+feet)
		asked[side] += want[side][len(want[side])-1]
	}
	layout.columns = count
	// The chart takes the lines that the panels do not ask for. It is
	// not on the screen when that leaves the panels too short.
	height := body
	if body-dashboardChart >= 9 {
		layout.chart = min(max(body-slices.Max(asked), dashboardChart), body*3/5, dashboardChartMost)
		height = body - layout.chart
	}
	next := make([]int, count)
	for i := range layout.boxes {
		side := layout.boxes[i].column
		layout.boxes[i].height = divide(want[side], full[side], height)[next[side]]
		next[side]++
	}
	return layout
}

// panel returns the content of a panel for the width of its lines.
func (d Dashboard) panel(kind, inner int) dashboardPanel {
	switch kind {
	case panelExpenses:
		return d.expensesPanel(inner)
	case panelPay:
		return d.payPanel(inner)
	case panelAccounts:
		return d.accountsPanel(inner)
	case panelProgress:
		return dashboardPanel{title: "Budgets & goals", lines: d.progressLines(inner, d.progressRows()), foot: []string{styleDim.Render("● budget  ◆ goal")}, rows: true}
	}
	return d.cardsPanel(inner)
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

// bar draws a line of a length for a part of a size: all of it at 100
// percent. A part above zero has one cell or more.
func bar(percent, size int, tint string) (line string, length int) {
	length = min(max(percent, 0), 100) * size / 100
	if percent > 0 && length == 0 {
		length = 1
	}
	return paint(tint, strings.Repeat("━", length)), length
}

// meter draws a bar on a track of a size, for a part of a limit.
func meter(percent, size int, tint string) string {
	line, length := bar(percent, size, tint)
	return line + styleDim.Render(strings.Repeat("━", size-length))
}

func b2i(value bool) int {
	if value {
		return 1
	}
	return 0
}

// monthDays returns the number of days of a YYYY-MM month.
func monthDays(month string) int {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return 0
	}
	return first.AddDate(0, 1, -1).Day()
}

// flowOf returns the incomes and the expenses of a currency.
func flowOf(flows []ResumeFlow, currency string) (ResumeFlow, bool) {
	for _, flow := range flows {
		if flow.Currency == currency {
			return flow, true
		}
	}
	return ResumeFlow{Currency: currency}, false
}

func (d Dashboard) format(amount int64) string { return money.Format(amount, d.currency) }

// upTo adds up the first days of a month.
func upTo(daily [31]int64, days int) (total int64) {
	for _, value := range daily[:min(max(days, 0), len(daily))] {
		total += value
	}
	return total
}

// compared returns the number of days of the month that the dashboard
// compares with the same days of the month before: the days up to today
// in the month of today, and all of them in a month that ended.
func (d Dashboard) compared() int {
	if d.resume.current() {
		return d.resume.Days
	}
	if d.resume.Days == 0 {
		return 0
	}
	return 31
}

// before names the days of the month before that a comparison uses:
// "1-18 Oct" or "Oct".
func (d Dashboard) before() string {
	first, err := time.Parse("2006-01", d.resume.Month)
	if err != nil {
		return ""
	}
	name := first.AddDate(0, -1, 0).Format("Jan")
	if d.resume.current() {
		return fmt.Sprintf("1-%d %s", d.resume.Days, name)
	}
	return name
}

// change tells how a value changed against the one before: "▲ 40%". It
// is empty when there is nothing to compare. good is the color of a
// value that grew.
func change(now, before int64, good bool) string {
	if before <= 0 {
		return ""
	}
	percent := (now - before) * 100 / before
	text, rose := fmt.Sprintf("▲ %d%%", min(percent, 999)), true
	switch {
	case percent == 0:
		return styleDim.Render("= 0%")
	case percent < 0:
		text, rose = fmt.Sprintf("▼ %d%%", -percent), false
	}
	if rose == good {
		return paint(colorIncome, text)
	}
	return paint(colorExpense, text)
}

// dashboardDue is a line of the panel of what is to pay: a bill of a
// credit card or an occurrence of a schedule.
type dashboardDue struct {
	date, code, title string
	// amount is negative for what the user pays.
	amount int64
	// late tells that the date passed, and today that it is today.
	late, today bool
	// onCard tells that a credit card pays it, so it takes no money
	// from an account.
	onCard bool
}

// dues returns the bills and the scheduled transactions of the
// currency that wait, the first date first.
func (d Dashboard) dues() []dashboardDue {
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
			amount: occurrence.View.Amount(), late: status == "overdue", today: status == "today", onCard: occurrence.View.OnCard,
		})
	}
	slices.SortStableFunc(rows, func(a, b dashboardDue) int { return cmp.Compare(a.date, b.date) })
	return rows
}

// balance returns the total of the accounts of the currency and their
// number.
func (d Dashboard) balance() (total int64, accounts int) {
	for _, current := range d.resume.Accounts {
		if current.Currency == d.currency {
			total += current.Balance()
			accounts++
		}
	}
	return total, accounts
}

// dashboardTile is one number of the line of tiles, with a line of text
// below it.
type dashboardTile struct {
	title, value, note string
}

// tiles returns the six tiles: three of the month and three of today.
func (d Dashboard) tiles() []dashboardTile {
	flow, _ := flowOf(d.resume.Flows, d.currency)
	previous, _ := flowOf(d.resume.Previous, d.currency)
	days := d.compared()
	against := func(now, before [31]int64, good bool) string {
		text := change(upTo(now, days), upTo(before, days), good)
		if text == "" {
			return ""
		}
		return text + styleDim.Render(" vs "+d.before())
	}
	net := styleBold.Foreground(lipgloss.Color(colorIncome))
	if flow.Net() < 0 {
		net = styleBold.Foreground(lipgloss.Color(colorExpense))
	}
	saved := ""
	if flow.Income > 0 && flow.Net() >= 0 {
		saved = styleDim.Render(fmt.Sprintf("%d%% of income saved", flow.Net()*100/flow.Income))
	}

	balance, accounts := d.balance()
	held := styleDim.Render(fmt.Sprintf("%d accounts", accounts))
	if accounts == 1 {
		held = styleDim.Render("1 account")
	}
	// Free is the balance less what takes money from an account until
	// the month of today ends. An income to come does not count: it is
	// a plan.
	var pay, late int64
	free, next := balance, ""
	for _, due := range d.dues() {
		if due.amount >= 0 {
			continue
		}
		pay -= due.amount
		if due.late {
			late++
		} else if next == "" {
			next = due.date
		}
		if !due.onCard && due.date <= d.resume.ScheduledUntil {
			free += due.amount
		}
	}
	waits := styleDim.Render("nothing waits")
	switch {
	case late > 0:
		waits = paint(colorExpense, fmt.Sprintf("%d late", late))
	case next != "":
		waits = styleDim.Render("next on " + next[8:] + "/" + next[5:7])
	}
	left := 1
	if today, err := time.Parse("2006-01-02", d.resume.Today); err == nil {
		left = monthDays(d.resume.Today[:len("2006-01")]) - today.Day() + 1
	}
	room, each := styleBold.Render(d.format(free)), fmt.Sprintf("%s /day · %d days left", d.format(free/int64(max(left, 1))), left)
	if left == 1 {
		each = "the last day of the month"
	}
	if free < 0 {
		room, each = styleBold.Foreground(lipgloss.Color(colorExpense)).Render(d.format(free)), "the balance does not cover the bills"
	}

	return []dashboardTile{
		{"Income", styleBold.Render(d.format(flow.Income)), against(flow.DailyIncome, previous.DailyIncome, true)},
		{"Expenses", styleBold.Render(d.format(flow.Expenses)), against(flow.Daily, previous.Daily, false)},
		{"Net", net.Render(d.format(flow.Net())), saved},
		{"Balance", styleBold.Render(d.format(balance)), held},
		{"To pay", styleBold.Render(d.format(pay)), waits},
		{"Free to month end", room, styleDim.Render(each)},
	}
}

// tileLines draws the tiles in one or two lines of boxes.
func (d Dashboard) tileLines(layout dashboardLayout) []string {
	var lines []string
	tiles := d.tiles()
	for start := 0; start < len(tiles); start += layout.tilesPerRow {
		row := make([]string, 3+b2i(layout.tall))
		for i, tile := range tiles[start : start+layout.tilesPerRow] {
			width := d.width / layout.tilesPerRow
			if i < d.width%layout.tilesPerRow {
				width++
			}
			title := cut(tile.title, width-6)
			row[0] += styleDim.Render("╭─ ") + styleAccent.Render(title) + styleDim.Render(" "+strings.Repeat("─", max(width-5-lipgloss.Width(title), 0))+"╮")
			texts := []string{tile.value}
			if layout.tall {
				texts = append(texts, tile.note)
			}
			for j, text := range texts {
				row[j+1] += styleDim.Render("│") + " " + fit(text, width-4) + " " + styleDim.Render("│")
			}
			row[len(row)-1] += styleDim.Render("╰" + strings.Repeat("─", width-2) + "╯")
		}
		lines = append(lines, row...)
	}
	return lines
}

func (d Dashboard) expensesPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Top expenses"}
	flow, _ := flowOf(d.resume.Flows, d.currency)
	if len(flow.Categories) == 0 {
		panel.lines = []string{styleDim.Render("No expenses in this month.")}
		return panel
	}
	previous, _ := flowOf(d.resume.Previous, d.currency)
	before := map[string][31]int64{}
	for _, spent := range previous.Categories {
		before[spent.Category.Code] = spent.Daily
	}
	amountWidth := 0
	for _, spent := range flow.Categories {
		amountWidth = max(amountWidth, lipgloss.Width(d.format(spent.Amount)))
	}
	// A line is: dot, name, bar, percent, amount and change. The bar
	// takes the room that the others leave. A narrow panel has no
	// change, and then no bar.
	const changeWidth = 6
	showChange := inner >= 44
	room := inner - 2 - 2 - 4 - 2 - amountWidth
	if showChange {
		room -= 2 + changeWidth
	}
	// The name takes what the longest one needs, and leaves six cells
	// or more to the bar.
	nameWidth := 0
	for _, spent := range flow.Categories {
		nameWidth = max(nameWidth, lipgloss.Width(spent.Category.Name))
	}
	nameWidth = max(min(nameWidth, 16, room-2-6), 6)
	barWidth := room - nameWidth - 2
	if barWidth < 3 {
		nameWidth, barWidth = min(room+2, 16), 0
	}
	days := d.compared()
	for _, spent := range flow.Categories {
		dot, _ := category.ColorByKey(spent.Category.Color)
		share := flow.percent(spent.Amount)
		left := paint(dot.Hex, "●") + " " + column(spent.Category.Name, nameWidth) + "  "
		if barWidth > 0 {
			line, length := bar(share, barWidth, colorExpense)
			left += line + strings.Repeat(" ", barWidth-length+2)
		}
		left += styleDim.Render(fmt.Sprintf("%3d%%", share))
		amount := d.format(spent.Amount)
		right := strings.Repeat(" ", amountWidth-lipgloss.Width(amount)) + amount
		if showChange {
			moved := change(upTo(spent.Daily, days), upTo(before[spent.Category.Code], days), false)
			right += "  " + moved + strings.Repeat(" ", max(changeWidth-lipgloss.Width(moved), 0))
		}
		panel.lines = append(panel.lines, spread(left, right, inner))
	}
	panel.rows = true
	return panel
}

func (d Dashboard) payPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "To pay"}
	rows := d.dues()
	if len(rows) == 0 {
		panel.lines = []string{styleDim.Render("Nothing to pay.")}
		return panel
	}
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
	panel.rows = true
	return panel
}

func (d Dashboard) accountsPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Accounts"}
	if len(d.resume.Accounts) == 0 {
		panel.lines = []string{styleDim.Render("No accounts.")}
		return panel
	}
	// The accounts of the currency come first.
	accounts := slices.Clone(d.resume.Accounts)
	slices.SortStableFunc(accounts, func(a, b account.Account) int {
		return cmp.Compare(b2i(a.Currency != d.currency), b2i(b.Currency != d.currency))
	})
	for _, current := range accounts {
		balance := money.Format(current.Balance(), current.Currency)
		name := column(current.Code, 5) + "  " + cut(current.Name, max(inner-2-5-2-2-lipgloss.Width(balance), 0))
		switch {
		case current.Currency != d.currency:
			name, balance = styleDim.Render(name), styleDim.Render(balance)
		case current.Balance() < 0:
			balance = styleError.Render(balance)
		}
		panel.lines = append(panel.lines, spread(swatch(current.Color, "●")+" "+name, balance, inner))
	}
	total, _ := d.balance()
	panel.foot = []string{spread(styleDim.Render("  Total "+d.currency), styleBold.Render(d.format(total)), inner)}
	panel.rows = true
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
	const fixed, minBar, maxBar = 2 + 5 + 2 + 1 + 4 + 2, 4, 24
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

// progressRows returns the budgets of today and the goals of the
// currency.
func (d Dashboard) progressRows() []progressRow {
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
	return rows
}

// cardRows returns the limit in use of the credit cards of the
// currency. It is yellow from 70 percent and red from 90.
func (d Dashboard) cardRows() []progressRow {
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
	return rows
}

func (d Dashboard) cardsPanel(inner int) dashboardPanel {
	panel := dashboardPanel{title: "Cards & notes", lines: d.progressLines(inner, d.cardRows()), rows: true}
	for _, current := range d.resume.Notes {
		date := noteRemind(current)
		if len(date) == len("02/01/2006") {
			date = date[:len("02/01")]
		}
		tint := noteColor(current.Status(d.resume.Today))
		panel.lines = append(panel.lines, spread(paint(tint, "•")+" "+cut(current.Title, max(inner-2-2-lipgloss.Width(date), 0)), paint(tint, date), inner))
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

var (
	colorCodes = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	// styleCursor is the row that has the cursor.
	styleCursor = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(colorDim)
)

// frame draws the border of a box around lines. The title is in the
// first line of the border, and note in the last one.
func frame(title, note string, lines []string, width int, border, heading lipgloss.Style) []string {
	title = cut(title, width-5)
	out := []string{border.Render("╭─") + heading.Render(title) + border.Render(" "+strings.Repeat("─", max(width-4-lipgloss.Width(title), 0))+"╮")}
	for _, line := range lines {
		out = append(out, border.Render("│")+line+border.Render("│"))
	}
	if note != "" {
		note = " " + cut(note, width-6) + " "
	}
	return append(out, border.Render("╰"+strings.Repeat("─", max(width-3-lipgloss.Width(note), 0))+note+"─╯"))
}

// draw draws a panel with its border. The row of the cursor shows in
// the panel that has the focus. When the panel has more rows than it
// shows, the last line of the border tells which ones are on the
// screen.
func (d Dashboard) draw(box dashboardBox, number int, focused bool) []string {
	border, heading := styleDim, styleBold
	if focused {
		border, heading = styleAccent, styleTitle
	}
	content, visible, inner := box.content, box.visible(), box.width-4
	offset := min(d.offsets[box.kind], max(len(content.lines)-visible, 0))
	var lines []string
	for i := offset; i < offset+visible; i++ {
		switch {
		case i >= len(content.lines):
			lines = append(lines, strings.Repeat(" ", box.width-2))
		case focused && content.rows && i == d.cursors[box.kind]:
			row := min(inner, dashboardRow)
			lines = append(lines, styleAccent.Render("▌")+styleCursor.Render(fit(colorCodes.ReplaceAllString(content.lines[i], ""), row))+strings.Repeat(" ", inner-row+1))
		default:
			lines = append(lines, " "+fit(content.lines[i], inner)+" ")
		}
	}
	for _, line := range box.feet() {
		lines = append(lines, " "+fit(line, inner)+" ")
	}
	position := ""
	if len(content.lines) > visible {
		position = fmt.Sprintf("%d-%d of %d", offset+1, offset+visible, len(content.lines))
	}
	return frame(fmt.Sprintf("[%d] %s", number, content.title), position, lines, box.width, border, heading)
}

// chart draws the expenses of each day of the month as bars, with the
// days below them. A day after today has no bar.
func (d Dashboard) chart(height int) []string {
	inner, rows := d.width-4, height-4
	flow, _ := flowOf(d.resume.Flows, d.currency)
	days, drawn := monthDays(d.resume.Month), d.resume.Days
	var top, total int64
	peak := 0
	for day, value := range flow.Daily[:min(drawn, len(flow.Daily))] {
		total += value
		if value > top {
			top, peak = value, day+1
		}
	}
	note := ""
	if top > 0 {
		note = fmt.Sprintf("avg %s /day · max %s on day %d", d.format(total/int64(drawn)), d.format(top), peak)
	}
	if days == 0 || top == 0 {
		lines := make([]string, rows+2)
		for i := range lines {
			lines[i] = strings.Repeat(" ", d.width-2)
		}
		lines[(rows+1)/2] = " " + fit(styleDim.Render("No expenses in this month."), inner) + " "
		return frame(" Expenses of each day", note, lines, d.width, styleDim, styleBold)
	}

	// Each day has a column of some cells: a bar and, with room, a gap.
	cell := min(max(inner/days, 1), 8)
	thick := max(cell-1, 1)
	const blocks = "▁▂▃▄▅▆▇█"
	var lines []string
	for row := range rows {
		base := int64(rows-1-row) * 8
		var line strings.Builder
		for day := range days {
			glyph := " "
			if day < drawn && flow.Daily[day] > 0 {
				// The height of a bar is in eighths of a line.
				eighths := max(flow.Daily[day]*int64(rows)*8/top, 1)
				switch {
				case eighths >= base+8:
					glyph = "█"
				case eighths > base:
					glyph = string([]rune(blocks)[eighths-base-1])
				}
			}
			line.WriteString(strings.Repeat(glyph, thick) + strings.Repeat(" ", cell-thick))
		}
		lines = append(lines, " "+fit(paint(colorExpense, line.String()), inner)+" ")
	}
	axis, labels := []rune(strings.Repeat("─", days*cell)), []rune(strings.Repeat(" ", days*cell+2))
	for day := 1; day <= days; day++ {
		if day != 1 && day%5 != 0 {
			continue
		}
		at := (day - 1) * cell
		axis[at] = '┬'
		copy(labels[at:], []rune(fmt.Sprint(day)))
	}
	lines = append(lines, " "+fit(styleDim.Render(string(axis)), inner)+" ", " "+fit(styleDim.Render(strings.TrimRight(string(labels), " ")), inner)+" ")
	return frame(" Expenses of each day", note, lines, d.width, styleDim, styleBold)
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
	layout := d.layout()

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
	lines := append([]string{fit(spread(left, strings.Join(currencies, " ")+" ", d.width), d.width)}, d.tileLines(layout)...)

	columns := make([][]string, layout.columns)
	for i, box := range layout.boxes {
		columns[box.column] = append(columns[box.column], d.draw(box, i+1, i == d.focus)...)
	}
	for i := range columns[0] {
		line := ""
		for _, column := range columns {
			line += column[i]
		}
		lines = append(lines, line)
	}
	if layout.chart > 0 {
		lines = append(lines, d.chart(layout.chart)...)
	}

	keys := styleDim.Render(" " + cut(dashboardKeys, d.width-2))
	if d.err != nil {
		keys = styleError.Render(" " + cut("Error: "+d.err.Error(), d.width-2))
	}
	view.SetContent(strings.Join(append(lines, fit(keys, d.width)), "\n"))
	return view
}
