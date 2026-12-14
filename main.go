// td keeps a todo list in a plain text file. See docs/design.md.
package main

import (
	"os"

	"github.com/qiaohao/td/internal/cli"
	"github.com/qiaohao/td/internal/tui"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, tui.Run))
}
