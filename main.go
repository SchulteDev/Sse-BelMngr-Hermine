package main

import (
	"os"

	"github.com/SchulteDev/Sse-BelMngr-Hermine/internal/cli"
)

func main() {
	if err := cli.Command.Execute(); err != nil {
		os.Exit(1)
	}
}
