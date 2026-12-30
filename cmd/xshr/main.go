package main

import (
	"github.com/sincerefly/xshr/internal/cli"
	"os"
)

func main() {
	c := cli.New()
	if e := c.Execute(); e != nil {
		jsonMode, _ := c.PersistentFlags().GetBool("json")
		cli.ReportError(os.Stderr, e, jsonMode)
		os.Exit(1)
	}
}
