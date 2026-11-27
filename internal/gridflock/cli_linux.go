package gridflock

import (
	"fmt"
	"os/exec"
)

func cliPath() (string, error) {
	path, err := exec.LookPath("openscad")
	if err != nil {
		return "", fmt.Errorf("OpenSCAD konnte im Suchpfad nicht gefunden werden: %w", err)
	}
	return path, nil
}
func hideConsole(cmd *exec.Cmd) {}
