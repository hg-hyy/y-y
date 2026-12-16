// Command yy is the desktop and command-line entry point of yy.
package main

import (
	"os"

	"yy/internal/app"
)

func main() {
	os.Exit(app.Main(os.Args[1:]))
}
