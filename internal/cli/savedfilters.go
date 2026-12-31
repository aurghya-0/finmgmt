package cli

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- saved filters ----------

func cmdFilter(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return filterList()
	}
	switch args[0] {
	case "save":
		return filterSave(args[1:])
	case "apply":
		return filterApply(args[1:])
	case "rm", "remove", "delete":
		return filterRm(args[1:])
	default:
		return fmt.Errorf("unknown filter subcommand %q (use save, list, apply or rm)", args[0])
	}
}

// addFilterFlags registers the filter spec flags shared by `list` and
// `filter save`.
type filterFlagValues struct {
	month, account, category, direction, search, from, to, sort string
	tags                                                        stringList
}

func filterSave(args []string) error {
	fs := newFS("filter save")
	name := fs.String("name", "", "name for the saved filter")
	month := fs.String("month", "", "month (YYYY-MM)")
	account := fs.String("account", "", "account name")
	category := fs.String("category", "", "category name")
	direction := fs.String("direction", "", "in or out")
	search := fs.String("search", "", "text to match (supports tag:name)")
	var tags stringList
	fs.Var(&tags, "tag", "tag to require (repeatable or comma-separated)")
	from := fs.String("from", "", "first date (YYYY-MM-DD)")
	to := fs.String("to", "", "last date (YYYY-MM-DD)")
	sortBy := fs.String("sort", "", "date, amount, account or category")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("filter save: -name is required")
	}
	spec := store.FilterSpec{
		Month: *month, Account: *account, Category: *category, Direction: *direction,
		Search: *search, Tags: []string(tags), StartDate: *from, EndDate: *to, Sort: *sortBy,
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.SaveFilter(*name, spec)
	if err != nil {
		return err
	}
	saved, err := s.SavedFilterByID(id)
	if err != nil {
		return err
	}
	fmt.Printf("Saved filter %q (#%d): %s\n", saved.Name, saved.ID, saved.Spec.Summary())
	return nil
}

func filterList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	filters, err := s.SavedFilters()
	if err != nil {
		return err
	}
	if len(filters) == 0 {
		fmt.Println(`No saved filters. Save one with: finmgmt filter save -name "Coffee" -search coffee`)
		return nil
	}
	rows := make([][]string, 0, len(filters))
	for _, f := range filters {
		rows = append(rows, []string{strconv.FormatInt(f.ID, 10), f.Name, f.Spec.Summary()})
	}
	printTable([]string{"ID", "NAME", "FILTER"}, rows)
	return nil
}

func filterApply(args []string) error {
	if len(args) == 0 {
		return errors.New("filter apply: filter name or id is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	saved, err := findSavedFilter(s, args[0])
	if err != nil {
		return err
	}
	tf, err := s.ResolveFilter(saved.Spec)
	if err != nil {
		return err
	}
	txs, err := s.Transactions(tf)
	if err != nil {
		return err
	}
	fmt.Printf("Applied filter %q (%s)\n\n", saved.Name, saved.Spec.Summary())
	return printTransactions(s, txs)
}

func filterRm(args []string) error {
	if len(args) == 0 {
		return errors.New("filter rm: filter name or id is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	saved, err := findSavedFilter(s, args[0])
	if err != nil {
		return err
	}
	if err := s.DeleteSavedFilter(saved.ID); err != nil {
		return err
	}
	fmt.Printf("Deleted filter %q (filter rm)\n", saved.Name)
	return nil
}

func findSavedFilter(s *store.Store, ref string) (*store.SavedFilter, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		f, err := s.SavedFilterByID(id)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no saved filter with id %d", id)
		}
		return f, err
	}
	f, err := s.SavedFilterByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no saved filter named %q", ref)
	}
	return f, err
}
