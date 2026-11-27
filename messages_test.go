package main

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"
	"testing"
)

func TestGermanNotifications(t *testing.T) {
	missing := &fs.PathError{Op: "fork/exec", Path: "slicer", Err: fs.ErrNotExist}
	for _, tc := range []struct {
		err     error
		message string
	}{
		{fmt.Errorf("Der Slicer konnte nicht gestartet werden: %w", missing), "Der Slicer konnte nicht gestartet werden: Die Datei oder der Ordner wurde nicht gefunden. (slicer)"},
		{errors.Join(syscall.EEXIST), "Dieser Name ist im Zielordner bereits vergeben."},
		{fs.ErrPermission, "Der Zugriff wurde verweigert."},
		{errors.New("Ungültiger Modellname"), "Ungültiger Modellname"},
	} {
		if got := userMessage(tc.err); got != tc.message {
			t.Errorf("userMessage(%v) = %q, want %q", tc.err, got, tc.message)
		}
	}
}
