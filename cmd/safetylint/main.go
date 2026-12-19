package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/rakeshavasarala/tui9s/safety/analyzer"
)

func main() {
	singlechecker.Main(analyzer.Analyzer)
}
