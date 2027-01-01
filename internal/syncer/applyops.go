package syncer

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

// applyServerOps applies MCP-originated mutations received from the server to
// the local database. Operations are ordered by revision and safe to replay
// when a push is retried: adds and deletes check for an existing row first,
// while edits set the changed fields again.
func applyServerOps(database *sql.DB, ops []syncapi.Op) (int, error) {
	if len(ops) == 0 {
		return 0, nil
	}
	st := store.New(database)
	applied := 0
	for _, op := range ops {
		var err error
		switch op.Kind {
		case syncapi.OpAddTransaction:
			err = applyAddTransaction(st, op.Payload)
		case syncapi.OpEditTransaction:
			err = applyEditTransaction(st, op.Payload)
		case syncapi.OpDeleteTransaction:
			var p syncapi.DeleteTransactionOp
			if err = json.Unmarshal(op.Payload, &p); err == nil {
				tx, foundErr := st.TransactionByUUID(p.UUID)
				if errors.Is(foundErr, store.ErrNotFound) {
					// Already absent (idempotent replay).
				} else if foundErr != nil {
					err = foundErr
				} else {
					err = st.DeleteTransaction(tx.ID)
				}
			}
		case syncapi.OpAddGoal:
			var p syncapi.AddGoalOp
			if err = json.Unmarshal(op.Payload, &p); err == nil {
				_, foundErr := st.GoalByUUID(p.UUID)
				if errors.Is(foundErr, store.ErrNotFound) {
					_, err = st.AddGoalWithUUID(p.Name, p.Target, p.Saved, p.DueDate, p.Notes, p.UUID)
				} else if foundErr != nil {
					err = foundErr
				}
			}
		case syncapi.OpContributeGoal:
			var p syncapi.ContributeGoalOp
			if err = json.Unmarshal(op.Payload, &p); err == nil {
				g, getErr := st.GoalByUUID(p.UUID)
				if getErr != nil {
					err = fmt.Errorf("goal %s not found: %w", p.UUID, getErr)
				} else {
					err = st.ContributeGoal(g.ID, p.Amount)
				}
			}
		default:
			err = fmt.Errorf("unknown server change kind %q", op.Kind)
		}
		if err != nil {
			return applied, fmt.Errorf("apply %s (revision %d): %w", op.Kind, op.Revision, err)
		}
		applied++
	}
	return applied, nil
}

func applyAddTransaction(st *store.Store, raw json.RawMessage) error {
	var p syncapi.AddTransactionOp
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if strings.TrimSpace(p.UUID) == "" {
		return errors.New("missing transaction uuid")
	}
	if _, err := st.TransactionByUUID(p.UUID); err == nil {
		return nil // idempotent replay
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	acc, err := st.AccountByName(p.Account)
	if err != nil {
		return fmt.Errorf("account %q: %w", p.Account, err)
	}
	var catID *int64
	if strings.TrimSpace(p.Category) != "" {
		cat, err := st.CategoryByName(p.Category)
		if err != nil {
			return fmt.Errorf("category %q: %w", p.Category, err)
		}
		catID = &cat.ID
	}
	_, err = st.AddTransaction(model.NewTransaction{
		UUID: p.UUID, AccountID: acc.ID, CategoryID: catID,
		Amount: p.Amount, Direction: p.Direction, Description: p.Description,
		Date: p.Date, Notes: p.Notes, Tags: p.Tags,
	})
	return err
}

func applyEditTransaction(st *store.Store, raw json.RawMessage) error {
	var p syncapi.EditTransactionOp
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	tx, err := st.TransactionByUUID(p.UUID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("transaction %s not found", p.UUID)
	}
	if err != nil {
		return err
	}
	nt := model.NewTransaction{
		UUID: tx.UUID, AccountID: tx.AccountID, CategoryID: tx.CategoryID,
		Amount: tx.Amount, Direction: tx.Direction, Description: tx.Description,
		Date: tx.Date, Notes: tx.Notes, Splits: tx.Splits, Tags: tx.Tags,
	}
	if p.Amount != nil {
		nt.Amount = *p.Amount
	}
	if p.Description != nil {
		nt.Description = *p.Description
	}
	if p.Account != nil {
		acc, err := st.AccountByName(*p.Account)
		if err != nil {
			return fmt.Errorf("account %q: %w", *p.Account, err)
		}
		nt.AccountID = acc.ID
	}
	if p.Category != nil {
		nt.Splits = nil
		if strings.TrimSpace(*p.Category) == "" {
			nt.CategoryID = nil
		} else {
			cat, err := st.CategoryByName(*p.Category)
			if err != nil {
				return fmt.Errorf("category %q: %w", *p.Category, err)
			}
			nt.CategoryID = &cat.ID
		}
	}
	if p.Date != nil {
		nt.Date = *p.Date
	}
	if p.Direction != nil {
		nt.Direction = *p.Direction
	}
	if p.Notes != nil {
		nt.Notes = *p.Notes
	}
	if p.Tags != nil {
		nt.Tags = append([]string(nil), (*p.Tags)...)
	}
	return st.UpdateTransaction(tx.ID, nt)
}
