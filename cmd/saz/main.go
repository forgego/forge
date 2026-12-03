package main

import (
	"fmt"
	"os"

	"github.com/gosaz-dev/gosaz/cli"
)

func main() {
	rootCmd := cli.BuildRootCommand()

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
