package cli

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- import rules ----------

func cmdRule(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return ruleList()
	}
	switch args[0] {
	case "add":
		return ruleAdd(args[1:])
	case "rm", "remove", "delete":
		return ruleRm(args[1:])
	default:
		return fmt.Errorf("unknown rule subcommand %q (use add, list or rm)", args[0])
	}
}

func ruleAdd(args []string) error {
	fs := newFS("rule add")
	pattern := fs.String("pattern", "", "text or regex to match against the description")
	category := fs.String("category", "", "category to assign")
	match := fs.String("match", "contains", "contains, equals or regex")
	direction := fs.String("direction", "any", "any, in or out")
	priority := fs.Int("priority", store.DefaultRulePriority, "lower runs first")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pattern == "" {
		return errors.New("rule add: -pattern is required")
	}
	if *category == "" {
		return errors.New("rule add: -category is required")
	}
	if !store.ValidMatchKind(*match) {
		return fmt.Errorf("match must be one of %v", store.ValidMatchKinds)
	}
	if !store.ValidRuleDirection(*direction) {
		return fmt.Errorf("direction must be one of %v", store.ValidRuleDirections)
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	cat, err := findCategory(s, *category)
	if err != nil {
		return err
	}
	id, err := s.AddRule(model.NewImportRule{
		Pattern: *pattern, MatchKind: *match, CategoryID: cat.ID,
		Direction: *direction, Priority: *priority,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Added rule #%d: %s %q → %s (direction %s, priority %d)\n",
		id, *match, *pattern, cat.Name, *direction, *priority)
	return nil
}

func ruleList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	rules, err := s.Rules()
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		fmt.Println(`No import rules. Add one with: finmgmt rule add -pattern "starbucks" -category Dining`)
		return nil
	}
	rows := make([][]string, 0, len(rules))
	for _, r := range rules {
		rows = append(rows, []string{
			strconv.FormatInt(r.ID, 10), strconv.Itoa(r.Priority), r.MatchKind,
			r.Pattern, orDash(r.CategoryName), r.Direction,
		})
	}
	printTable([]string{"ID", "PRIORITY", "MATCH", "PATTERN", "CATEGORY", "DIRECTION"}, rows)
	return nil
}

func ruleRm(args []string) error {
	if len(args) == 0 {
		return errors.New("rule rm: rule id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid rule id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.DeleteRule(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no rule with id %d", id)
		}
		return err
	}
	fmt.Printf("Deleted rule #%d\n", id)
	return nil
}
