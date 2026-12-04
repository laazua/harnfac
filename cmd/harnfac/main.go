package main

import (
	"context"
	"os"

	"harnfac/internal/app"
)

func main() {
	os.Exit(app.RunCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
