// Package debt tracks what the user owes and the amounts offered to settle it.
package debt

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"finux/src/code"
	"finux/src/money"

	"gorm.io/gorm"
)

const (
	MaxTitle       = 60
	MaxDescription = 200
)

// Debt tracks a creditor's claim. Amounts are in minor units. A nil amount is unknown.
type Debt struct {
	ID          uint   `gorm:"primaryKey"`
	Title       string `gorm:"size:60"`
	Description string `gorm:"size:200"`
	Code        string `gorm:"uniqueIndex;size:5"`
	Currency    string
	Original    int64
	Current     *int64
	Offer       *int64
	DueDate     string `gorm:"size:10"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
	SettledOn   string         `gorm:"size:10;not null;default:''"`
	// SettledPaid records what the user confirmed on SettledOn.
	SettledPaid int64

	Paid      int64 `gorm:"-"`
	Scheduled int64 `gorm:"-"`
}

// Increase is the amount by which the known balance exceeds the original amount.
func (d Debt) Increase() *int64 {
	if d.Current == nil {
		return nil
	}
	return new(max(*d.Current-d.Original, 0))
}

// Archived reports whether the debt is archived.
func (d Debt) Archived() bool { return d.DeletedAt.Valid }

func (d Debt) Status(today string) string {
	if d.SettledOn != "" {
		return "settled"
	}
	if d.DueDate != "" && d.DueDate < today {
		return "overdue"
	}
	return "open"
}

// Discount returns the reduction from the known creditor balance at settlement.
func (d Debt) Discount() *int64 {
	if d.SettledOn == "" || d.Current == nil {
		return nil
	}
	return new(max(*d.Current-d.SettledPaid, 0))
}

// Validate checks the fields of a debt.
func (d Debt) Validate() error {
	title := strings.TrimSpace(d.Title)
	if title == "" {
		return errors.New("title is required")
	}
	if utf8.RuneCountInString(title) > MaxTitle {
		return fmt.Errorf("title is too long: the limit is %d characters", MaxTitle)
	}
	if utf8.RuneCountInString(strings.TrimSpace(d.Description)) > MaxDescription {
		return fmt.Errorf("description is too long: the limit is %d characters", MaxDescription)
	}
	if err := code.Validate(d.Code); err != nil {
		return err
	}
	if !money.Valid(d.Currency) {
		return fmt.Errorf("unknown currency %q: use one of %s", d.Currency, strings.Join(money.Codes(), ", "))
	}
	if d.Original <= 0 {
		return errors.New("original amount must be more than zero")
	}
	if d.Current != nil && *d.Current < 0 {
		return errors.New("current amount cannot be negative")
	}
	if d.Offer != nil && *d.Offer < 0 {
		return errors.New("offer cannot be negative")
	}
	if d.DueDate != "" {
		if _, err := time.Parse(time.DateOnly, d.DueDate); err != nil {
			return fmt.Errorf("invalid due date %q", d.DueDate)
		}
	}
	return nil
}
