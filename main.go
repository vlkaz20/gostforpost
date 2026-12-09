package main

import (
	"os"

	"github.com/vlkaz20/gostforpost/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
