package main

import (
	"fmt"
	"os"

	"finmgmt/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "finmgmt:", err)
		os.Exit(1)
	}
}
