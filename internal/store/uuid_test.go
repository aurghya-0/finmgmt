package store

import (
	"errors"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestTransactionAndGoalUUIDs(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	id1, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 100, Direction: "out", Description: "One", Date: "2027-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 200, Direction: "out", Description: "Two", Date: "2027-03-02",
	})
	if err != nil {
		t.Fatal(err)
	}
	tx1, err := s.TransactionByID(id1)
	if err != nil {
		t.Fatal(err)
	}
	tx2, err := s.TransactionByID(id2)
	if err != nil {
		t.Fatal(err)
	}
	if len(tx1.UUID) != 32 || len(tx2.UUID) != 32 || tx1.UUID == tx2.UUID {
		t.Fatalf("transaction uuids = %q, %q", tx1.UUID, tx2.UUID)
	}
	byUUID, err := s.TransactionByUUID(tx1.UUID)
	if err != nil || byUUID.ID != id1 || byUUID.Description != "One" {
		t.Errorf("TransactionByUUID = %+v err=%v", byUUID, err)
	}
	if _, err := s.TransactionByUUID("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing TransactionByUUID err = %v", err)
	}
	// Edits preserve the UUID.
	nt := model.NewTransaction{
		AccountID: acc.ID, Amount: 150, Direction: "out", Description: "One edited", Date: "2027-03-01",
	}
	if err := s.UpdateTransaction(id1, nt); err != nil {
		t.Fatal(err)
	}
	updated, err := s.TransactionByID(id1)
	if err != nil || updated.UUID != tx1.UUID || updated.Description != "One edited" {
		t.Errorf("updated transaction = %+v err=%v", updated, err)
	}

	// Goals get UUIDs too and AddGoalWithUUID preserves an explicit one.
	gid, err := s.AddGoal("Trip", 10000, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.GoalByID(gid)
	if err != nil || len(g.UUID) != 32 {
		t.Fatalf("goal = %+v err=%v", g, err)
	}
	byGoalUUID, err := s.GoalByUUID(g.UUID)
	if err != nil || byGoalUUID.ID != gid {
		t.Errorf("GoalByUUID = %+v err=%v", byGoalUUID, err)
	}
	explicit := "0123456789abcdef0123456789abcdef"
	if _, err := s.AddGoalWithUUID("Stable", 5000, 100, "2027-06-01", "n", explicit); err != nil {
		t.Fatal(err)
	}
	stable, err := s.GoalByUUID(explicit)
	if err != nil || stable.Name != "Stable" || stable.Saved != 100 {
		t.Errorf("GoalByUUID explicit = %+v err=%v", stable, err)
	}
	if _, err := s.GoalByUUID("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing GoalByUUID err = %v", err)
	}
}
