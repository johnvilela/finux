package ui

import (
	"strings"
	"testing"

	"finux/src/debt"
)

func TestDebtFormPreservesUnknownAndZeroAmounts(t *testing.T) {
	initial := debt.Debt{Title: "Loan", Code: "LOAN", Currency: "BRL", Original: 100_000, Offer: new(int64(0))}
	f := NewDebtForm(initial, true, free)
	view := plain(f.View().Content)
	for _, want := range []string{"Edit debt", "Original amount", "Current balance", "Settlement offer", "Due date"} {
		if !strings.Contains(view, want) {
			t.Fatalf("debt form lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Opening balance") || strings.Contains(view, "Currency") {
		t.Fatalf("edit form shows unrelated or immutable fields:\n%s", view)
	}
	f = form(t, send(t, f, keySave))
	got := f.Debt()
	if !f.Submitted() || got.Currency != "BRL" || got.Original != 100_000 || got.Current != nil || got.Offer == nil || *got.Offer != 0 {
		t.Fatalf("submitted %v, debt = %+v, error %q", f.Submitted(), got, f.Error())
	}
}

func TestNewDebtFormRequiresOriginalAmount(t *testing.T) {
	f := NewDebtForm(debt.Debt{Title: "Loan", Code: "LOAN", Currency: "BRL"}, false, free)
	f = form(t, send(t, f, keySave))
	if f.Submitted() || f.Focus() != FieldTarget || f.Error() != "Original amount is required" {
		t.Fatalf("submitted %v, focus %v, error %q", f.Submitted(), f.Focus(), f.Error())
	}
}
