package main

import (
	"context"
	"log"
	"os"

	"github.com/lhsazevedo/gdworkbench/internal/cli"
)

func main() {
	app := cli.NewApp()

	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
