//go:build !windows

package main

import (
	"fmt"
	"os/exec"
)

func openBrowser(url string) error {
	return exec.Command("xdg-open", url).Start()
}

func showErrorDialog(title, message string) {
	fmt.Printf("%s\n%s\n", title, message)
}
