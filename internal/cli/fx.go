package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- exchange rates ----------

func cmdFX(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return fxList()
	}
	switch args[0] {
	case "set":
		return fxSet(args[1:])
	case "rm", "remove", "delete":
		return fxRm(args[1:])
	default:
		return fmt.Errorf("unknown fx subcommand %q (use set, list or rm)", args[0])
	}
}

func fxSet(args []string) error {
	fs := newFS("fx set")
	base := fs.String("base", "", "base currency, e.g. USD")
	quote := fs.String("quote", "", "quote currency, e.g. EUR")
	rate := fs.String("rate", "", "units of quote per 1 base, e.g. 0.92")
	date := fs.String("date", "", "effective date (YYYY-MM-DD), default today")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *base == "" || *quote == "" || *rate == "" {
		return errors.New("fx set: -base, -quote and -rate are required")
	}
	micros, err := store.ParseFXRate(*rate)
	if err != nil {
		return err
	}
	when, err := normDate(*date)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.SetFXRate(*base, *quote, micros, when); err != nil {
		return err
	}
	fmt.Printf("Set FX rate: 1 %s = %s %s on %s\n",
		strings.ToUpper(strings.TrimSpace(*base)), store.FormatFXRate(micros), strings.ToUpper(strings.TrimSpace(*quote)), when)
	return nil
}

func fxList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	rates, err := s.FXRates()
	if err != nil {
		return err
	}
	if len(rates) == 0 {
		fmt.Println("No exchange rates. Add one with: finmgmt fx set -base USD -quote EUR -rate 0.92")
		return nil
	}
	rows := make([][]string, 0, len(rates))
	for _, r := range rates {
		rows = append(rows, []string{r.Base, r.Quote, store.FormatFXRate(r.RateMicros), r.Date})
	}
	printTable([]string{"BASE", "QUOTE", "RATE", "DATE"}, rows)
	return nil
}

func fxRm(args []string) error {
	fs := newFS("fx rm")
	base := fs.String("base", "", "base currency")
	quote := fs.String("quote", "", "quote currency")
	date := fs.String("date", "", "effective date (YYYY-MM-DD)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *base == "" || *quote == "" || *date == "" {
		return errors.New("fx rm: -base, -quote and -date are required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.DeleteFXRate(*base, *quote, *date); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no rate for %s→%s on %s", upper(*base), upper(*quote), *date)
		}
		return err
	}
	fmt.Printf("Deleted FX rate %s→%s on %s\n", upper(*base), upper(*quote), *date)
	return nil
}

func upper(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
