package main

import (
	"fmt"
	"os"

	"github.com/forgego/forge/cli"
)

func main() {
	fmt.Fprintln(os.Stderr, "forge: this command is now called saz; forge stops working in v1")
	rootCmd := cli.BuildRootCommand()
	rootCmd.Use = "forge"

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
