//go:build !windows && !darwin

package main

import "fmt"

func main() {
	fmt.Println("sopwith-camel-desktop is a native desktop wrapper for Windows/macOS. Use 'sopwith-camel' or 'sopwith-camel tui' on this platform.")
}
