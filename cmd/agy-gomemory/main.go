package main

import (
	"context"
	"os"

	"github.com/Sayoner-000/agy-gomemory/internal/infrastructure"
)

func main() {
	infrastructure.EnsureAgentArgv0()
	app := infrastructure.NewApp(os.Stdin, os.Stdout, os.Stderr)
	os.Exit(app.Run(context.Background(), os.Args[1:]))
}
