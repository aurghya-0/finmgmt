package cli

import (
	"fmt"
	"strings"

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
	integrityErr := s.CheckIntegrity()
	backupDir, err := backup.Dir()
	if err != nil {
		return err
	}
	backups, err := backup.List()
	if err != nil {
		return err
	}
	integrity := "ok"
	if integrityErr != nil {
		integrity = integrityErr.Error()
	}
	fmt.Printf("finmgmt %s\n", version.String())
	fmt.Printf("database   %s (ok)\n", path)
	fmt.Printf("integrity  %s\n", integrity)
	fmt.Printf("backups    %s (%d snapshot(s))\n", backupDir, len(backups))
	if integrityErr != nil {
		return fmt.Errorf("database integrity check failed: %w", integrityErr)
	}
	missingRates, err := s.MissingFXRates()
	if err != nil {
		return err
	}
	if len(missingRates) == 0 {
		fmt.Printf("rates      ok\n")
	} else {
		fmt.Printf("rates      missing %s (1:1 fallback)\n", strings.Join(missingRates, ", "))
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
	fmt.Printf("records    %d account(s), %d categories, %d bills, %d transactions\n",
		len(accounts), len(categories), len(bills), len(txs))
	fmt.Printf("currency   %s\n", s.DisplayCurrency())
	if len(missingRates) > 0 {
		return fmt.Errorf("missing exchange rates: %s", strings.Join(missingRates, ", "))
	}
	return nil
}
