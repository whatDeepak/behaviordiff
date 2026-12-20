// Command behaviordiff reports the behaviors a dependency bump added when a project's tests run.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.0.0-spike"

func run(args []string, out io.Writer) int {
	if len(args) > 0 && args[0] == "version" {
		fmt.Fprintln(out, version)
		return 0
	}
	fmt.Fprintln(out, "usage: behaviordiff version")
	return 2
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}
