package main

import (
	"fmt"
	"os"

	"github.com/aurghya-0/finmgmt/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "finmgmt:", err)
		os.Exit(1)
	}
}
