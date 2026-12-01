package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"finux/src/account"
	"finux/src/card"
	"finux/src/category"
	"finux/src/note"
	"finux/src/schedule"
)

// sampleDashboard returns a dashboard of sampleResume with the month
// before, a credit card, two schedules and a note, and the months that
// it loaded.
func sampleDashboard(t *testing.T, width, height int) (tea.Model, *[]string) {
	t.Helper()
	resume := sampleResume()
	resume.ScheduledUntil = "2026-11-30"
	flow := &resume.Flows[0]
	flow.Daily[2], flow.Daily[9], flow.DailyIncome[4] = 20000, 50000, 300000
	flow.Categories[0].Daily[2] = 17500
	// The month before had less expenses and more income up to day 18.
	before := ResumeFlow{Currency: "BRL", Income: 400000, Expenses: 90000}
	before.Daily[0], before.Daily[25], before.DailyIncome[4] = 50000, 40000, 400000
	before.Categories = []ResumeCategory{{Category: category.Category{Code: "A"}, Amount: 35000}}
	before.Categories[0].Daily[3] = 35000
	resume.Previous = []ResumeFlow{before}
	resume.Bills = append(resume.Bills, ResumeBill{
		Card: card.Card{Code: "AMEX", Currency: "USD"},
		Bill: card.Bill{Period: "2026-11", ClosesOn: "2026-10-25", DueOn: "2026-11-05", Spent: 38000},
	})
	resume.Cards = []card.Card{{Code: "VISA", Name: "Visa", Color: "purple", Currency: "BRL", Limit: 100000, Used: 95000}}
	resume.Scheduled = []ResumeOccurrence{
		{Date: "2026-11-10", View: ScheduleView{Schedule: schedule.Schedule{Code: "NET", Title: "Internet", Type: schedule.Expense, Value: 9990}, Account: account.Account{Code: "INTER", Currency: "BRL"}}},
		{Date: "2026-11-30", View: ScheduleView{Schedule: schedule.Schedule{Code: "SAL", Title: "Salary", Type: schedule.Income, Value: 500000}, Account: account.Account{Code: "INTER", Currency: "BRL"}}},
	}
	resume.Notes = []note.Note{{ID: 1, Title: "Call the bank", RemindOn: "2026-11-17"}}
	var months []string
	load := func(month string) (Resume, error) {
		months = append(months, month)
		if month == "2026-09" {
			return Resume{}, errors.New("no data")
		}
		next := resume
		next.Month = month
		return next, nil
	}
	return send(t, NewDashboard(resume, load), tea.WindowSizeMsg{Width: width, Height: height}), &months
}

func dashboardText(model tea.Model) string { return plain(model.View().Content) }

// sized checks that the screen fills the terminal and no more.
func sized(t *testing.T, out string, width, height int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != height {
		t.Errorf("dashboard has %d lines, want %d:\n%s", len(lines), height, out)
	}
	for _, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Errorf("line is %d wide, want %d: %q", got, width, line)
		}
	}
}

func TestDashboardShowsTheTilesAndThePanels(t *testing.T) {
	model, _ := sampleDashboard(t, 130, 44)
	if !model.View().AltScreen {
		t.Error("the dashboard does not use the alternate screen")
	}
	out := dashboardText(model)
	for _, want := range []string{
		"November 2026", "day 18 of 30",
		// The tiles, with the comparison with the same days of October.
		"Income", "R$ 3.000,00", "▼ 25% vs 1-18 Oct", "Expenses", "R$ 700,00", "▲ 40% vs 1-18 Oct", "Net", "R$ 2.300,00", "76% of income saved",
		"Balance", "R$ 1.224,51", "2 accounts", "To pay", "R$ 199,90", "1 late", "Free to month end", "R$ 1.124,61", "R$ 86,50 /day · 13 days left",
		"[1] Top expenses", "Name A", "25%", "▼ 50%", "R$ 175,00", "Name G",
		"[2] To pay", "! 10/11  NET", "Internet", "R$ 99,90", "05/12  VISA", "To receive", "R$ 5.000,00",
		"[3] Accounts", "INTER", "R$ 1.234,56", "Total BRL", "WISE",
		"[4] Budgets & goals", "FOOD", "87%", "TRIP",
		"[5] Cards & notes", "95%", "R$ 950,00", "Call the bank",
		"Expenses of each day", "avg R$ 38,88 /day", "max R$ 500,00", "█", "┬", " 10 ", " 30",
		"q quit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, out)
		}
	}
	for _, absent := range []string{"AMEX", "$380.00", "░"} {
		if strings.Contains(out, absent) {
			t.Errorf("dashboard in BRL has %q:\n%s", absent, out)
		}
	}
	sized(t, out, 130, 44)
}

func TestDashboardFitsASmallTerminal(t *testing.T) {
	model, _ := sampleDashboard(t, dashboardMinWidth, dashboardMinHeight)
	out := dashboardText(model)
	sized(t, out, dashboardMinWidth, dashboardMinHeight)
	// A short terminal has no room for the chart.
	for _, want := range []string{"R$ 3.000,00", "Free to month end", "[1] Top expenses", "[3] Accounts"} {
		if !strings.Contains(out, want) {
			t.Errorf("small dashboard lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Expenses of each day") {
		t.Errorf("small dashboard has the chart:\n%s", out)
	}
	for _, size := range [][2]int{{100, 30}, {188, 46}, {250, 70}, {80, 24}} {
		model, _ = sampleDashboard(t, size[0], size[1])
		sized(t, dashboardText(model), size[0], size[1])
	}
	model, _ = sampleDashboard(t, dashboardMinWidth-1, 40)
	if out := dashboardText(model); !strings.Contains(out, "too small") || strings.Contains(out, "Top expenses") {
		t.Errorf("dashboard of a narrow terminal:\n%s", out)
	}
}

func TestDashboardChangesTheCurrency(t *testing.T) {
	model, _ := sampleDashboard(t, 130, 44)
	model = send(t, model, text("c")...)
	out := dashboardText(model)
	// USD has no budget and no goal: their panel is not on the screen.
	for _, want := range []string{"AMEX", "$380.00", "Total USD", "$500.00", "No expenses in this month", "[4] Cards & notes"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard in USD lacks %q:\n%s", want, out)
		}
	}
	for _, absent := range []string{"Internet", "Budgets & goals", "vs 1-18 Oct"} {
		if strings.Contains(out, absent) {
			t.Errorf("dashboard in USD has %q:\n%s", absent, out)
		}
	}
	sized(t, out, 130, 44)
	// After the last currency comes the first one.
	if out := dashboardText(send(t, model, text("c")...)); !strings.Contains(out, "Total BRL") {
		t.Errorf("the second c did not go back to BRL:\n%s", out)
	}
}

func TestDashboardChangesTheMonth(t *testing.T) {
	model, months := sampleDashboard(t, 130, 44)
	model = send(t, model, keyLeft)
	if out := dashboardText(model); !strings.Contains(out, "October 2026") || strings.Contains(out, "day 18") {
		t.Errorf("dashboard after left:\n%s", out)
	}
	model = send(t, model, keyRight, keyRight)
	if out := dashboardText(model); !strings.Contains(out, "December 2026") {
		t.Errorf("dashboard after two times right:\n%s", out)
	}
	model = send(t, model, text("t")...)
	model = send(t, model, text("r")...)
	if got := strings.Join(*months, " "); got != "2026-10 2026-11 2026-12 2026-11 2026-11" {
		t.Errorf("loaded months = %q", got)
	}
	// A month that does not load keeps the screen and shows the error.
	model = send(t, model, keyLeft, keyLeft)
	if out := dashboardText(model); !strings.Contains(out, "October 2026") || !strings.Contains(out, "no data") {
		t.Errorf("dashboard after an error:\n%s", out)
	}
}

// selected returns the line of the row that has the cursor.
func selected(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "▌") {
			return line
		}
	}
	return ""
}

func TestDashboardMovesTheCursor(t *testing.T) {
	model, _ := sampleDashboard(t, 100, dashboardMinHeight)
	out := dashboardText(model)
	if !strings.Contains(selected(out), "Name A") || strings.Contains(out, "Name G") {
		t.Fatalf("the cursor must start on the first category, in a panel too short for all:\n%s", out)
	}
	for range 10 {
		model = send(t, model, keyDown)
	}
	if out := dashboardText(model); !strings.Contains(selected(out), "Name G") || strings.Contains(out, "Name A") {
		t.Errorf("after down, the cursor must be on the last category:\n%s", out)
	}
	for range 10 {
		model = send(t, model, keyUp)
	}
	if out := dashboardText(model); !strings.Contains(selected(out), "Name A") {
		t.Errorf("after up, the cursor must be on the first category:\n%s", out)
	}
	// Tab and the numbers move the focus, and each panel keeps its row.
	model = send(t, model, keyTab, keyDown)
	if out := dashboardText(model); !strings.Contains(selected(out), "SAL") {
		t.Errorf("after tab and down, the cursor must be on the second line of 'To pay':\n%s", out)
	}
	model = send(t, model, text("3")...)
	if out := dashboardText(model); !strings.Contains(selected(out), "INTER") {
		t.Errorf("after 3, the cursor must be on the first account:\n%s", out)
	}
	model = send(t, model, keyShiftTab, keyShiftTab)
	if out := dashboardText(model); !strings.Contains(selected(out), "Name A") {
		t.Errorf("the cursor of 'To pay' moved the one of 'Top expenses':\n%s", out)
	}
	// A number without a panel does nothing.
	if out := dashboardText(send(t, model, text("9")...)); !strings.Contains(selected(out), "Name A") {
		t.Errorf("9 moved the focus:\n%s", out)
	}
}

func TestDashboardQuits(t *testing.T) {
	for _, key := range []tea.Msg{text("q")[0], keyEscape, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		model, _ := sampleDashboard(t, 130, 44)
		_, cmd := model.Update(key)
		if cmd == nil {
			t.Fatalf("%v gives no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v does not quit", key)
		}
	}
}
