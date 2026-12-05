package debt

import "testing"

func TestIncreaseRequiresCurrentAmount(t *testing.T) {
	debt := Debt{Original: 100_000}
	if got := debt.Increase(); got != nil {
		t.Fatalf("increase without a current amount = %d, want unavailable", *got)
	}
	debt.Current = new(int64(150_000))
	if got := debt.Increase(); got == nil || *got != 50_000 {
		t.Fatalf("increase = %v, want 50000", got)
	}
	debt.Current = new(int64(80_000))
	if got := debt.Increase(); got == nil || *got != 0 {
		t.Fatalf("increase after balance decreased = %v, want 0", got)
	}
}

func TestDebtAmountValidation(t *testing.T) {
	valid := Debt{Title: "Personal loan", Code: "LOAN", Currency: "BRL", Original: 100_000}
	if err := valid.Validate(); err != nil {
		t.Fatalf("minimum valid debt: %v", err)
	}
	for name, change := range map[string]func(*Debt){
		"zero original":    func(d *Debt) { d.Original = 0 },
		"negative current": func(d *Debt) { d.Current = new(int64(-1)) },
		"negative offer":   func(d *Debt) { d.Offer = new(int64(-1)) },
	} {
		t.Run(name, func(t *testing.T) {
			debt := valid
			change(&debt)
			if err := debt.Validate(); err == nil {
				t.Fatal("accepted invalid amount")
			}
		})
	}
}
