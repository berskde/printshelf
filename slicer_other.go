//go:build !windows

package main

import "os/exec"

func startSlicer(slicer, file string) error {
	cmd := exec.Command(slicer, file)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
