package store

import "github.com/aurghya-0/finmgmt/internal/model"

// SetBudget creates or updates the monthly budget for a category.
func (s *Store) SetBudget(categoryID, amount int64) error {
	if amount < 0 {
		return errInvalid("budget must not be negative")
	}
	_, err := s.DB.Exec(`INSERT INTO budgets(category_id, amount) VALUES(?, ?)
		ON CONFLICT(category_id) DO UPDATE SET amount = excluded.amount`, categoryID, amount)
	return err
}

// DeleteBudget removes a category's budget.
func (s *Store) DeleteBudget(categoryID int64) error {
	_, err := s.DB.Exec(`DELETE FROM budgets WHERE category_id = ?`, categoryID)
	return err
}

// Budgets lists budgets with this month's spending per category.
func (s *Store) Budgets(month string) ([]model.Budget, error) {
	rows, err := s.DB.Query(`
		SELECT b.category_id, c.name, b.amount,
			COALESCE((SELECT SUM(t.amount) FROM transactions t
				WHERE t.category_id = b.category_id
				  AND substr(t.date, 1, 7) = ?
				  AND t.direction = 'out'
				  AND t.transfer_group IS NULL), 0)
		FROM budgets b
		JOIN categories c ON c.id = b.category_id
		ORDER BY c.name COLLATE NOCASE`, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Budget
	for rows.Next() {
		var b model.Budget
		if err := rows.Scan(&b.CategoryID, &b.Category, &b.Amount, &b.Spent); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
