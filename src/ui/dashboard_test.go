package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"finux/src/account"
	"finux/src/card"
	"finux/src/note"
	"finux/src/schedule"
)

// sampleDashboard returns a dashboard of sampleResume with a credit
// card, a schedule and a note, and the months that it loaded.
func sampleDashboard(t *testing.T, width, height int) (tea.Model, *[]string) {
	t.Helper()
	resume := sampleResume()
	resume.Flows[0].Daily[2], resume.Flows[0].Daily[9] = 20000, 50000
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

func TestDashboardShowsThePanels(t *testing.T) {
	model, _ := sampleDashboard(t, 100, 40)
	view := model.View()
	if !view.AltScreen {
		t.Error("the dashboard does not use the alternate screen")
	}
	out := dashboardText(model)
	for _, want := range []string{
		"November 2026", "day 18 of 30", "[1] Month", "[2] Accounts", "[3] Top expenses", "[4] To pay", "[5] Budgets & goals", "[6] Cards & notes",
		"Income", "R$ 3.000,00", "R$ 700,00", "R$ 2.300,00", "R$ 38,88 /day", "█",
		"INTER", "R$ 1.234,56", "Total BRL", "R$ 1.224,51", "WISE",
		"Name A", "25%", "R$ 175,00", "Name G",
		"! 10/11  NET", "Internet", "R$ 99,90", "05/12  VISA", "To pay", "R$ 199,90", "To receive", "R$ 5.000,00",
		"FOOD", "87%", "TRIP", "25%",
		"VISA", "95%", "R$ 950,00", "Call the bank",
		"q quit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, out)
		}
	}
	// The bill and the budget of another currency are not in the screen.
	for _, absent := range []string{"AMEX", "$380.00"} {
		if strings.Contains(out, absent) {
			t.Errorf("dashboard in BRL has %q:\n%s", absent, out)
		}
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 40 {
		t.Errorf("dashboard has %d lines, want 40", len(lines))
	}
	for _, line := range lines {
		if width := lipgloss.Width(line); width != 100 {
			t.Errorf("line is %d wide, want 100: %q", width, line)
		}
	}
}

func TestDashboardFitsASmallTerminal(t *testing.T) {
	model, _ := sampleDashboard(t, dashboardMinWidth, dashboardMinHeight)
	lines := strings.Split(dashboardText(model), "\n")
	if len(lines) != dashboardMinHeight {
		t.Errorf("dashboard has %d lines, want %d", len(lines), dashboardMinHeight)
	}
	for _, line := range lines {
		if width := lipgloss.Width(line); width != dashboardMinWidth {
			t.Errorf("line is %d wide, want %d: %q", width, dashboardMinWidth, line)
		}
	}
	model, _ = sampleDashboard(t, dashboardMinWidth-1, 40)
	if out := dashboardText(model); !strings.Contains(out, "too small") || strings.Contains(out, "[1] Month") {
		t.Errorf("dashboard of a narrow terminal:\n%s", out)
	}
}

func TestDashboardChangesTheCurrency(t *testing.T) {
	model, _ := sampleDashboard(t, 100, 40)
	model = send(t, model, text("c")...)
	out := dashboardText(model)
	for _, want := range []string{"AMEX", "$380.00", "Total USD", "$500.00", "No incomes or expenses"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard in USD lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Internet") {
		t.Errorf("dashboard in USD has a schedule in BRL:\n%s", out)
	}
	// After the last currency comes the first one.
	if out := dashboardText(send(t, model, text("c")...)); !strings.Contains(out, "Total BRL") {
		t.Errorf("the second c did not go back to BRL:\n%s", out)
	}
}

func TestDashboardChangesTheMonth(t *testing.T) {
	model, months := sampleDashboard(t, 100, 40)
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

func TestDashboardScrollsTheFocusedPanel(t *testing.T) {
	model, _ := sampleDashboard(t, 100, dashboardMinHeight)
	if out := dashboardText(model); !strings.Contains(out, "Name A") || strings.Contains(out, "Name G") {
		t.Fatalf("the short panel must show the first categories only:\n%s", out)
	}
	model = send(t, model, text("3")...)
	for range 10 {
		model = send(t, model, keyDown)
	}
	if out := dashboardText(model); strings.Contains(out, "Name A") || !strings.Contains(out, "Name G") {
		t.Errorf("after down, the panel must show the last categories:\n%s", out)
	}
	for range 10 {
		model = send(t, model, keyUp)
	}
	if out := dashboardText(model); !strings.Contains(out, "Name A") {
		t.Errorf("after up, the panel must show the first category:\n%s", out)
	}
	// Tab moves the focus, and the other panels keep their place.
	model = send(t, model, keyTab, keyDown, keyShiftTab)
	if out := dashboardText(model); !strings.Contains(out, "Name A") {
		t.Errorf("a scroll of panel 4 moved panel 3:\n%s", out)
	}
}

func TestDashboardQuits(t *testing.T) {
	for _, key := range []tea.Msg{text("q")[0], keyEscape, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		model, _ := sampleDashboard(t, 100, 40)
		_, cmd := model.Update(key)
		if cmd == nil {
			t.Fatalf("%v gives no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v does not quit", key)
		}
	}
}
