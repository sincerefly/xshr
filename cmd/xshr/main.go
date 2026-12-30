package main

import (
	"fmt"
	"os"
	"xshr/internal/cli"
)

func main() {
	if e := cli.New().Execute(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
