package debt

import (
	"errors"
	"path/filepath"
	"testing"

	"finux/src/storage"
)

func TestStoreDebtLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finux.db")
	if _, err := storage.Init(path, &Debt{}); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	store := NewStore(db)
	original := Debt{Title: " Loan ", Code: " loan ", Currency: "BRL", Original: 100_000, Current: new(int64(200_000))}
	if err := store.Create(&original); err != nil {
		t.Fatal(err)
	}
	found, err := store.Find("loan", false)
	if err != nil || found.ID != original.ID || found.Title != "Loan" || found.Code != "LOAN" {
		t.Fatalf("find = %+v, %v", found, err)
	}
	found.Current, found.Offer = nil, new(int64(75_000))
	if err := store.Update(&found); err != nil {
		t.Fatal(err)
	}
	got, err := store.Find("1", false)
	if err != nil || got.Current != nil || got.Offer == nil || *got.Offer != 75_000 {
		t.Fatalf("updated debt = %+v, %v", got, err)
	}
	if err := store.Archive(got.ID); err != nil {
		t.Fatal(err)
	}
	if active, err := store.List(false); err != nil || len(active) != 0 {
		t.Fatalf("active list = %+v, %v", active, err)
	}
	if all, err := store.List(true); err != nil || len(all) != 1 || !all[0].Archived() {
		t.Fatalf("all debts = %+v, %v", all, err)
	}
	if err := store.Update(&got); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update archived debt = %v, want ErrNotFound", err)
	}
	if err := store.Restore(got.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Find("loan", false); err != nil {
		t.Fatal(err)
	}
}
