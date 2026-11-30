//go:build !windows

package cli

// consoleReport is only meaningful on Windows, where consoles have windows.
func consoleReport() string { return "done" }
