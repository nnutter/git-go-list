package main

import (
	"context"
	"os"

	fang "charm.land/fang/v2"

	"github.com/nnutter/git-go-list/internal/cli"
)

var version string //nolint:unmodified // The linker sets this via -X.

func main() {
	if err := fang.Execute(
		context.Background(),
		cli.NewRoot(),
		fang.WithVersion(version),
	); err != nil {
		os.Exit(1)
	}
}
