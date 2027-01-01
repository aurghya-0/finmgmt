package store

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// AddGoal creates a savings goal and returns its ID.
func (s *Store) AddGoal(name string, target, saved int64, dueDate, notes string) (int64, error) {
	return s.AddGoalWithUUID(name, target, saved, dueDate, notes, "")
}

// AddGoalWithUUID creates a savings goal with an explicit sync UUID (or a
// generated one when uuid is empty).
func (s *Store) AddGoalWithUUID(name string, target, saved int64, dueDate, notes, uuid string) (int64, error) {
	if name == "" {
		return 0, errInvalid("goal name is required")
	}
	if target <= 0 {
		return 0, errInvalid("target must be greater than zero")
	}
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		generated, err := newUUID()
		if err != nil {
			return 0, err
		}
		uuid = generated
	}
	res, err := s.DB.Exec(`INSERT INTO goals(name, target, saved, due_date, notes, uuid) VALUES(?, ?, ?, ?, ?, ?)`,
		name, target, saved, dueDate, notes, uuid)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Goals lists all savings goals.
func (s *Store) Goals() ([]model.Goal, error) {
	rows, err := s.DB.Query(`SELECT id, name, target, saved, due_date, notes, COALESCE(uuid, '') FROM goals ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Goal
	for rows.Next() {
		var g model.Goal
		if err := rows.Scan(&g.ID, &g.Name, &g.Target, &g.Saved, &g.DueDate, &g.Notes, &g.UUID); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GoalByID fetches one goal.
func (s *Store) GoalByID(id int64) (*model.Goal, error) {
	var g model.Goal
	err := s.DB.QueryRow(`SELECT id, name, target, saved, due_date, notes, COALESCE(uuid, '') FROM goals WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.Target, &g.Saved, &g.DueDate, &g.Notes, &g.UUID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// GoalByUUID fetches one goal by its stable sync UUID.
func (s *Store) GoalByUUID(uuid string) (*model.Goal, error) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return nil, ErrNotFound
	}
	var g model.Goal
	err := s.DB.QueryRow(`SELECT id, name, target, saved, due_date, notes, COALESCE(uuid, '') FROM goals WHERE uuid = ?`, uuid).
		Scan(&g.ID, &g.Name, &g.Target, &g.Saved, &g.DueDate, &g.Notes, &g.UUID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// UpdateGoal replaces a goal's editable fields.
func (s *Store) UpdateGoal(g model.Goal) error {
	if g.Target <= 0 {
		return errInvalid("target must be greater than zero")
	}
	_, err := s.DB.Exec(`UPDATE goals SET name = ?, target = ?, saved = ?, due_date = ?, notes = ? WHERE id = ?`,
		g.Name, g.Target, g.Saved, g.DueDate, g.Notes, g.ID)
	return err
}

// ContributeGoal adds (or with a negative amount, withdraws) money to a goal.
func (s *Store) ContributeGoal(id, amount int64) error {
	if amount == 0 {
		return errInvalid("amount must not be zero")
	}
	res, err := s.DB.Exec(`UPDATE goals SET saved = saved + ? WHERE id = ?`, amount, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteGoal removes a goal.
func (s *Store) DeleteGoal(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM goals WHERE id = ?`, id)
	return err
}
