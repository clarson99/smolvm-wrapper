// Command svm runs AI agents inside per-directory smolvm microVMs.
package main

import (
	"context"
	"os"

	"svm/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Environ(), os.Getwd))
}
