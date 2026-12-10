//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("sopwith-camel-desktop is a Windows WebView2 native app. Use 'sopwith-camel' or 'sopwith-camel tui' on this platform.")
}
