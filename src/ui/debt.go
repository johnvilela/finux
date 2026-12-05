package ui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"finux/src/debt"
	"finux/src/money"
	"finux/src/transaction"
)

func NewDebtForm(initial debt.Debt, edit bool, taken func(string) bool) Form {
	title := "New debt"
	if edit {
		title = "Edit debt"
	}
	f := Form{title: title, debt: &initial, edit: edit, taken: taken}
	f.currency = max(0, slices.Index(money.Codes(), initial.Currency))
	settled := initial.SettledOn != ""
	hidden := map[Field]bool{
		FieldKind: true, FieldBalance: true, FieldLimit: true, FieldClosing: true, FieldDue: true, FieldColor: true, FieldCurrency: edit,
		FieldTarget: settled, FieldDebtCurrent: settled, FieldDebtOffer: settled,
	}
	for _, field := range budgetFields {
		hidden[field] = true
	}
	optional := func(amount *int64) string {
		if amount == nil {
			return ""
		}
		return money.Input(*amount, initial.Currency)
	}
	values := map[Field]string{
		FieldName: initial.Title, FieldCode: initial.Code, FieldDescription: initial.Description,
		FieldDebtCurrent: optional(initial.Current), FieldDebtOffer: optional(initial.Offer),
	}
	if initial.Original > 0 {
		values[FieldTarget] = money.Input(initial.Original, initial.Currency)
	}
	if initial.DueDate != "" {
		values[FieldDate] = transaction.FormatDate(initial.DueDate)
	}
	f.build(hidden, "", values, "Personal loan", "PLOAN")
	f.inputs[FieldDescription].CharLimit = debt.MaxDescription
	f.inputs[FieldDebtCurrent].Placeholder = "optional, before linked payments"
	f.inputs[FieldDebtOffer].Placeholder = "optional"
	return f
}

func (f Form) Debt() debt.Debt {
	d := *f.debt
	d.Title = strings.TrimSpace(f.Value(FieldName))
	d.Code = f.Value(FieldCode)
	d.Description = strings.TrimSpace(f.Value(FieldDescription))
	d.Currency = f.currencyCode()
	d.DueDate, _ = transaction.ParseDate(f.Value(FieldDate))
	if d.SettledOn == "" {
		d.Original, _ = money.Parse(f.Value(FieldTarget), d.Currency)
		optional := func(field Field) *int64 {
			if amount, err := money.Parse(f.Value(field), d.Currency); err == nil {
				return &amount
			}
			return nil
		}
		d.Current, d.Offer = optional(FieldDebtCurrent), optional(FieldDebtOffer)
	}
	return d
}

func debtAmount(value *int64, currency string) string {
	if value == nil {
		return "-"
	}
	return money.Format(*value, currency)
}

func DebtEntries(debts []debt.Debt, today string) []Entry {
	entries := make([]Entry, len(debts))
	for i, d := range debts {
		entries[i] = Entry{Code: d.Code, Name: d.Title, Description: debtStatus(d, today), Value: debtAmount(d.Current, d.Currency)}
	}
	return entries
}

func debtStatus(d debt.Debt, today string) string {
	if d.Archived() {
		return "archived"
	}
	return d.Status(today)
}

func DebtTable(debts []debt.Debt, today string, plain bool, sink RecordSink) string {
	if len(debts) == 0 {
		return "No debts yet. Run 'finux debt add'.\n"
	}
	headers := []string{"CODE", "TITLE", "STATUS", "CURRENT", "OFFER", "PAID"}
	rows := make([][]string, len(debts))
	for i, d := range debts {
		rows[i] = []string{d.Code, d.Title, debtStatus(d, today), debtAmount(d.Current, d.Currency), debtAmount(d.Offer, d.Currency), money.Format(d.Paid, d.Currency)}
	}
	if sink != nil {
		sink("Debts", headers, rows)
		return ""
	}
	if plain {
		return plainTable(headers, rows, len(headers)-1)
	}
	return table.New().Border(lipgloss.RoundedBorder()).BorderStyle(styleDim).
		Headers(headers...).Rows(rows...).String() + "\n"
}

func DebtDetails(d debt.Debt, today string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n\nID: %d\n", d.Code, d.Title, d.ID)
	if d.Description != "" {
		fmt.Fprintln(&b, d.Description)
	}
	fields := [][2]string{
		{"Status", debtStatus(d, today)}, {"Original", money.Format(d.Original, d.Currency)},
		{"Current", debtAmount(d.Current, d.Currency)}, {"Offer", debtAmount(d.Offer, d.Currency)},
		{"Increase", debtAmount(d.Increase(), d.Currency)},
		{"Paid", money.Format(d.Paid, d.Currency)},
	}
	if d.Scheduled > 0 {
		fields = append(fields, [2]string{"Scheduled", money.Format(d.Scheduled, d.Currency)})
	}
	if d.SettledOn != "" {
		fields = append(fields, [2]string{"Settled", transaction.FormatDate(d.SettledOn)}, [2]string{"Discount", debtAmount(d.Discount(), d.Currency)})
	}
	if d.DueDate != "" {
		fields = append(fields, [2]string{"Due", transaction.FormatDate(d.DueDate)})
	}
	for _, field := range fields {
		fmt.Fprintf(&b, "%-11s%s\n", field[0], field[1])
	}
	return b.String()
}
