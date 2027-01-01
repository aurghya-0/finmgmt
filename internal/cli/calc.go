package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/calc"
)

func cmdCalc(args []string) error {
	if len(args) == 0 {
		return errors.New(`calc: expression is required (e.g. finmgmt calc "1200/3")`)
	}
	expr := strings.TrimSpace(strings.Join(args, " "))
	v, err := calc.Eval(calc.Env{}, expr)
	if err != nil {
		return fmt.Errorf("calc: %w", err)
	}
	fmt.Println(calc.Format(v))
	return nil
}
