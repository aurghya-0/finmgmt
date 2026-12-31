package cli

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- tags ----------

func cmdTag(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return tagList()
	}
	switch args[0] {
	case "add":
		return tagAdd(args[1:])
	case "rm", "remove", "delete":
		return tagRm(args[1:])
	default:
		return fmt.Errorf("unknown tag subcommand %q (use add, list or rm)", args[0])
	}
}

func tagAdd(args []string) error {
	fs := newFS("tag add")
	name := fs.String("name", "", "tag name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("tag add: -name is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddTag(*name)
	if err != nil {
		return err
	}
	fmt.Printf("Added tag %q (#%d)\n", *name, id)
	return nil
}

func tagList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	tags, err := s.Tags()
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		fmt.Println("No tags. Add one with: finmgmt tag add -name work")
		return nil
	}
	rows := make([][]string, 0, len(tags))
	for _, t := range tags {
		rows = append(rows, []string{strconv.FormatInt(t.ID, 10), t.Name, strconv.Itoa(t.Count)})
	}
	printTable([]string{"ID", "NAME", "TRANSACTIONS"}, rows)
	return nil
}

func tagRm(args []string) error {
	if len(args) == 0 {
		return errors.New("tag rm: tag name or id is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	t, err := findTag(s, args[0])
	if err != nil {
		return err
	}
	if err := s.DeleteTag(t.ID); err != nil {
		return err
	}
	fmt.Printf("Deleted tag %q\n", t.Name)
	return nil
}

func findTag(s *store.Store, ref string) (*model.Tag, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		tags, err := s.Tags()
		if err != nil {
			return nil, err
		}
		for _, t := range tags {
			if t.ID == id {
				return &t, nil
			}
		}
		return nil, fmt.Errorf("no tag with id %d", id)
	}
	t, err := s.TagByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no tag named %q", ref)
	}
	return t, err
}
