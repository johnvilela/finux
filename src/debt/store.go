package debt

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"finux/src/code"

	"gorm.io/gorm"
)

var ErrNotFound = errors.New("debt not found")
var ErrSettled = errors.New("debt is settled; reopen it first")

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) CodeTaken(value string) (bool, error) {
	var count int64
	err := s.db.Unscoped().Model(&Debt{}).Where("code = ?", code.Normalize(value)).Count(&count).Error
	return count > 0, err
}

func prepare(d *Debt) error {
	d.Title = strings.TrimSpace(d.Title)
	d.Description = strings.TrimSpace(d.Description)
	d.Code = code.Normalize(d.Code)
	return d.Validate()
}

func (s *Store) Create(d *Debt) error {
	if err := prepare(d); err != nil {
		return err
	}
	return s.db.Create(d).Error
}

func (s *Store) Update(d *Debt, fields ...string) error {
	if err := prepare(d); err != nil {
		return err
	}
	if len(fields) == 0 {
		fields = []string{"Title", "Code", "Description", "Original", "Current", "Offer", "DueDate"}
	}
	query := s.db.Model(&Debt{}).Where("id = ?", d.ID)
	financial := slices.ContainsFunc(fields, func(field string) bool {
		return field == "Original" || field == "Current" || field == "Offer"
	})
	if financial {
		if d.SettledOn != "" {
			return ErrSettled
		}
		query = query.Where("settled_on = ''")
	}
	return affected(query.Select(fields).Updates(d))
}

func (s *Store) Settle(id uint, date string, paid int64) error {
	return affected(s.db.Model(&Debt{}).Where("id = ? AND settled_on = ''", id).
		Updates(map[string]any{"settled_on": date, "settled_paid": paid}))
}

func (s *Store) Reopen(id uint) error {
	return affected(s.db.Model(&Debt{}).Where("id = ? AND settled_on <> ''", id).
		Updates(map[string]any{"settled_on": "", "settled_paid": 0}))
}

func (s *Store) List(includeArchived bool) ([]Debt, error) {
	query := s.db
	if includeArchived {
		query = query.Unscoped()
	}
	debts := []Debt{}
	err := query.Order("title COLLATE NOCASE, id").Find(&debts).Error
	return debts, err
}

func (s *Store) Find(reference string, includeArchived bool) (Debt, error) {
	query := s.db
	if includeArchived {
		query = query.Unscoped()
	}
	reference = code.Normalize(reference)
	if id, err := strconv.ParseUint(reference, 10, 64); err == nil {
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("code = ?", reference)
	}
	var d Debt
	err := query.Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Debt{}, ErrNotFound
	}
	return d, err
}

func (s *Store) Archive(id uint) error { return affected(s.db.Delete(&Debt{}, id)) }

func (s *Store) Restore(id uint) error {
	return affected(s.db.Unscoped().Model(&Debt{}).Where("id = ? AND deleted_at IS NOT NULL", id).Update("deleted_at", nil))
}

func affected(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
