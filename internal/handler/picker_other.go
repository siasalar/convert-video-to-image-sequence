//go:build !windows

package handler

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// nativePickFolder opens a native folder picker dialog on macOS and Linux.
// Returns the selected path, or empty string if the user cancelled.
// Returns an error if no picker is available.
func nativePickFolder() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("osascript", "-e",
			`set f to POSIX path of (choose folder with prompt "Select output folder")`+"\nreturn f")
		out, err := cmd.Output()
		if err != nil {
			return "", nil // user cancelled
		}
		return strings.TrimSpace(string(out)), nil

	default:
		if _, lookErr := exec.LookPath("zenity"); lookErr == nil {
			cmd := exec.Command("zenity", "--file-selection", "--directory", "--title=Select output folder")
			out, err := cmd.Output()
			if err != nil {
				return "", nil // user cancelled
			}
			return strings.TrimSpace(string(out)), nil
		}
		if _, lookErr := exec.LookPath("kdialog"); lookErr == nil {
			cmd := exec.Command("kdialog", "--getexistingdirectory", ".")
			out, err := cmd.Output()
			if err != nil {
				return "", nil // user cancelled
			}
			return strings.TrimSpace(string(out)), nil
		}
		return "", fmt.Errorf("no folder picker available (install zenity or kdialog)")
	}
}
