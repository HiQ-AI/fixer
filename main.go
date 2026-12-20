package main

import (
	_ "time/tzdata"

	"github.com/HiQ-AI/fixer/internal/cli"
)

var version = "dev"

func main() {
	cli.Execute(version)
}
