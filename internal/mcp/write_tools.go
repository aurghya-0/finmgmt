package mcp

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

func (r *Registry) registerWriteTools() {
	r.add(ToolDef{
		Name:        "add_transaction",
		Description: "Record a new income or expense transaction in an account. The change is logged and synced to the desktop app.",
		InputSchema: objectSchema(map[string]any{
			"account":     stringProp("Account name or ID."),
			"amount":      amountProp("Positive amount in major units, e.g. 45.90."),
			"description": stringProp("Transaction description."),
			"category":    stringProp("Category name or ID (optional)."),
			"date":        stringProp("Date (YYYY-MM-DD), defaults to today."),
			"direction":   map[string]any{"type": "string", "enum": []string{"out", "in"}, "description": "out for an expense (default), in for income."},
			"notes":       stringProp("Optional notes."),
			"tags":        stringListProp("Tag names (comma-separated string or array)."),
		}, "account", "amount"),
	}, func(st *store.Store, raw json.RawMessage) (any, error) { return r.writeAddTransaction(st, raw) })

	r.add(ToolDef{
		Name:        "edit_transaction",
		Description: "Edit an existing transaction by stable UUID (preferred) or ID. Changes sync back to the desktop app.",
		InputSchema: objectSchema(map[string]any{
			"uuid":        stringProp("Stable transaction UUID (preferred)."),
			"id":          integerProp("Server transaction ID."),
			"amount":      amountProp("New positive amount in major units."),
			"description": stringProp("New description."),
			"account":     stringProp("New account name or ID."),
			"category":    stringProp("New category name or ID; empty string clears it."),
			"date":        stringProp("New date (YYYY-MM-DD)."),
			"direction":   map[string]any{"type": "string", "enum": []string{"out", "in"}, "description": "New direction."},
			"notes":       stringProp("New notes."),
			"tags":        stringListProp("Replacement tags (comma-separated string or array; empty clears tags)."),
		}),
	}, func(st *store.Store, raw json.RawMessage) (any, error) { return r.writeEditTransaction(st, raw) })

	r.add(ToolDef{
		Name:        "delete_transaction",
		Description: "Delete a transaction by stable UUID (preferred) or ID. Deleting a transfer deletes both sides; syncs to the desktop app.",
		InputSchema: objectSchema(map[string]any{
			"uuid": stringProp("Stable transaction UUID (preferred)."),
			"id":   integerProp("Server transaction ID."),
		}),
	}, func(st *store.Store, raw json.RawMessage) (any, error) { return r.writeDeleteTransaction(st, raw) })

	r.add(ToolDef{
		Name:        "add_goal",
		Description: "Create a savings goal. The change is logged and synced to the desktop app.",
		InputSchema: objectSchema(map[string]any{
			"name":     stringProp("Goal name."),
			"target":   amountProp("Target amount in major units."),
			"saved":    amountProp("Starting saved amount in major units (optional)."),
			"due_date": stringProp("Target date (YYYY-MM-DD, optional)."),
			"notes":    stringProp("Optional notes."),
		}, "name", "target"),
	}, func(st *store.Store, raw json.RawMessage) (any, error) { return r.writeAddGoal(st, raw) })

	r.add(ToolDef{
		Name:        "contribute_goal",
		Description: "Add or withdraw money from a savings goal by stable UUID (preferred) or ID. Syncs to the desktop app.",
		InputSchema: objectSchema(map[string]any{
			"uuid":   stringProp("Stable goal UUID (preferred)."),
			"id":     integerProp("Server goal ID."),
			"amount": amountProp("Amount in major units; negative withdraws."),
		}, "amount"),
	}, func(st *store.Store, raw json.RawMessage) (any, error) { return r.writeContributeGoal(st, raw) })
}

func (r *Registry) writeAddTransaction(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Account     flexString  `json:"account"`
		Amount      flexString  `json:"amount"`
		Description string      `json:"description"`
		Category    string      `json:"category"`
		Date        string      `json:"date"`
		Direction   string      `json:"direction"`
		Notes       string      `json:"notes"`
		Tags        flexStrings `json:"tags"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(args.Account)) == "" {
		return nil, errors.New("account is required")
	}
	if strings.TrimSpace(string(args.Amount)) == "" {
		return nil, errors.New("amount is required")
	}
	acc, err := resolveAccount(s, string(args.Account))
	if err != nil {
		return nil, err
	}
	amount, err := money.Parse(string(args.Amount))
	if err != nil {
		return nil, err
	}
	if amount <= 0 {
		return nil, errors.New("amount must be greater than zero")
	}
	date, err := normalizeDate(args.Date)
	if err != nil {
		return nil, err
	}
	direction := strings.ToLower(strings.TrimSpace(args.Direction))
	if direction == "" {
		direction = "out"
	}
	if direction != "in" && direction != "out" {
		return nil, errors.New(`direction must be "in" or "out"`)
	}
	var catID *int64
	catName := ""
	if strings.TrimSpace(args.Category) != "" {
		cat, err := resolveCategory(s, args.Category)
		if err != nil {
			return nil, err
		}
		catID = &cat.ID
		catName = cat.Name
	}
	tags := cleanTags(args.Tags)
	id, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: catID, Amount: amount, Direction: direction,
		Description: args.Description, Date: date, Notes: args.Notes, Tags: tags,
	})
	if err != nil {
		return nil, err
	}
	tx, err := s.TransactionByID(id)
	if err != nil {
		return nil, err
	}
	payload := syncapi.AddTransactionOp{
		UUID: tx.UUID, Account: tx.AccountName, Category: catName, Amount: tx.Amount,
		Direction: tx.Direction, Description: tx.Description, Date: tx.Date,
		Notes: tx.Notes, Tags: tx.Tags,
	}
	if err := r.recordOp(syncapi.OpAddTransaction, payload); err != nil {
		_ = s.DeleteTransaction(id)
		return nil, err
	}
	return map[string]any{"transaction": transactionView(*tx)}, nil
}

func (r *Registry) writeEditTransaction(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		UUID        string       `json:"uuid"`
		ID          flexInt64    `json:"id"`
		Amount      *flexString  `json:"amount"`
		Description *string      `json:"description"`
		Account     *flexString  `json:"account"`
		Category    *string      `json:"category"`
		Date        *string      `json:"date"`
		Direction   *string      `json:"direction"`
		Notes       *string      `json:"notes"`
		Tags        *flexStrings `json:"tags"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	existing, err := lookupTransaction(s, args.UUID, args.ID)
	if err != nil {
		return nil, err
	}
	nt := model.NewTransaction{
		UUID: existing.UUID, AccountID: existing.AccountID, CategoryID: existing.CategoryID,
		Amount: existing.Amount, Direction: existing.Direction, Description: existing.Description,
		Date: existing.Date, Notes: existing.Notes, Splits: existing.Splits, Tags: existing.Tags,
	}
	op := syncapi.EditTransactionOp{UUID: existing.UUID}
	changed := false
	if args.Amount != nil {
		amount, err := money.Parse(string(*args.Amount))
		if err != nil {
			return nil, err
		}
		nt.Amount = amount
		op.Amount = &amount
		changed = true
	}
	if args.Description != nil {
		nt.Description = *args.Description
		op.Description = args.Description
		changed = true
	}
	if args.Account != nil {
		acc, err := resolveAccount(s, string(*args.Account))
		if err != nil {
			return nil, err
		}
		nt.AccountID = acc.ID
		name := acc.Name
		op.Account = &name
		changed = true
	}
	if args.Category != nil {
		nt.Splits = nil
		catName := ""
		if strings.TrimSpace(*args.Category) == "" {
			nt.CategoryID = nil
		} else {
			cat, err := resolveCategory(s, *args.Category)
			if err != nil {
				return nil, err
			}
			nt.CategoryID = &cat.ID
			catName = cat.Name
		}
		op.Category = &catName
		changed = true
	}
	if args.Date != nil {
		date, err := normalizeDate(*args.Date)
		if err != nil {
			return nil, err
		}
		nt.Date = date
		op.Date = &date
		changed = true
	}
	if args.Direction != nil {
		direction := strings.ToLower(strings.TrimSpace(*args.Direction))
		if direction != "in" && direction != "out" {
			return nil, errors.New(`direction must be "in" or "out"`)
		}
		nt.Direction = direction
		op.Direction = &direction
		changed = true
	}
	if args.Notes != nil {
		nt.Notes = *args.Notes
		op.Notes = args.Notes
		changed = true
	}
	if args.Tags != nil {
		tags := cleanTags(*args.Tags)
		nt.Tags = tags
		op.Tags = &tags
		changed = true
	}
	if !changed {
		return nil, errors.New("provide at least one field to edit")
	}
	if err := s.UpdateTransaction(existing.ID, nt); err != nil {
		return nil, err
	}
	tx, err := s.TransactionByID(existing.ID)
	if err != nil {
		return nil, err
	}
	if err := r.recordOp(syncapi.OpEditTransaction, op); err != nil {
		return nil, err
	}
	return map[string]any{"transaction": transactionView(*tx)}, nil
}

func (r *Registry) writeDeleteTransaction(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		UUID string    `json:"uuid"`
		ID   flexInt64 `json:"id"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	tx, err := lookupTransaction(s, args.UUID, args.ID)
	if err != nil {
		return nil, err
	}
	if err := s.DeleteTransaction(tx.ID); err != nil {
		return nil, err
	}
	if err := r.recordOp(syncapi.OpDeleteTransaction, syncapi.DeleteTransactionOp{UUID: tx.UUID}); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": true, "id": tx.ID, "uuid": tx.UUID}, nil
}

func (r *Registry) writeAddGoal(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Name    string      `json:"name"`
		Target  flexString  `json:"target"`
		Saved   *flexString `json:"saved"`
		DueDate string      `json:"due_date"`
		Notes   string      `json:"notes"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Name) == "" {
		return nil, errors.New("name is required")
	}
	if strings.TrimSpace(string(args.Target)) == "" {
		return nil, errors.New("target is required")
	}
	target, err := money.Parse(string(args.Target))
	if err != nil {
		return nil, err
	}
	var saved int64
	if args.Saved != nil && strings.TrimSpace(string(*args.Saved)) != "" {
		saved, err = money.Parse(string(*args.Saved))
		if err != nil {
			return nil, err
		}
		if saved < 0 {
			return nil, errors.New("saved must not be negative")
		}
	}
	due := ""
	if strings.TrimSpace(args.DueDate) != "" {
		d, err := normalizeDate(args.DueDate)
		if err != nil {
			return nil, err
		}
		due = d
	}
	id, err := s.AddGoal(strings.TrimSpace(args.Name), target, saved, due, args.Notes)
	if err != nil {
		return nil, err
	}
	g, err := s.GoalByID(id)
	if err != nil {
		return nil, err
	}
	payload := syncapi.AddGoalOp{
		UUID: g.UUID, Name: g.Name, Target: g.Target, Saved: g.Saved,
		DueDate: g.DueDate, Notes: g.Notes,
	}
	if err := r.recordOp(syncapi.OpAddGoal, payload); err != nil {
		_ = s.DeleteGoal(id)
		return nil, err
	}
	return map[string]any{"goal": goalView(*g)}, nil
}

func (r *Registry) writeContributeGoal(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		UUID   string     `json:"uuid"`
		ID     flexInt64  `json:"id"`
		Amount flexString `json:"amount"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	g, err := lookupGoal(s, args.UUID, args.ID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(args.Amount)) == "" {
		return nil, errors.New("amount is required")
	}
	amount, err := money.Parse(string(args.Amount))
	if err != nil {
		return nil, err
	}
	if amount == 0 {
		return nil, errors.New("amount must not be zero")
	}
	if err := s.ContributeGoal(g.ID, amount); err != nil {
		return nil, err
	}
	updated, err := s.GoalByID(g.ID)
	if err != nil {
		return nil, err
	}
	if err := r.recordOp(syncapi.OpContributeGoal, syncapi.ContributeGoalOp{UUID: g.UUID, Amount: amount}); err != nil {
		return nil, err
	}
	return map[string]any{"goal": goalView(*updated)}, nil
}
