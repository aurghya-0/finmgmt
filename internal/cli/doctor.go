package cli

import (
	"fmt"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/version"
)

// cmdDoctor checks that the local installation can reach its data and backups.
func cmdDoctor() error {
	path, err := config.DBPath()
	if err != nil {
		return err
	}
	d, err := db.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	s := store.New(d)
	if err := s.Seed(); err != nil {
		return err
	}
	accounts, err := s.Accounts()
	if err != nil {
		return err
	}
	categories, err := s.Categories()
	if err != nil {
		return err
	}
	bills, err := s.Bills(true)
	if err != nil {
		return err
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		return err
	}
	backupDir, err := backup.Dir()
	if err != nil {
		return err
	}
	backups, err := backup.List()
	if err != nil {
		return err
	}
	fmt.Printf("finmgmt %s\n", version.String())
	fmt.Printf("database   %s (ok)\n", path)
	fmt.Printf("backups    %s (%d snapshot(s))\n", backupDir, len(backups))
	fmt.Printf("records    %d account(s), %d categories, %d bills, %d transactions\n",
		len(accounts), len(categories), len(bills), len(txs))
	fmt.Printf("currency   %s\n", s.Currency())
	return nil
}
