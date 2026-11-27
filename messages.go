package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	lib3mf "github.com/3MFConsortium/lib3mf.go/v2"
)

// dialogError handles errors supplied by the native picker. The system's
// diagnostic may be in any language, so keep it in the log.
func dialogError(err error) error {
	if err == nil {
		return nil
	}
	log.Printf("Dateiauswahl: %v", err)
	return errors.New("Der Auswahldialog konnte nicht geöffnet werden.")
}

// The desktop API keeps domain messages and translates system errors before
// the webview displays them. Classify by error type, regardless of OS locale.
func userMessage(err error) string {
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		var messages []string
		for _, child := range e.Unwrap() {
			messages = append(messages, userMessage(child))
		}
		return strings.Join(messages, " ")
	case *fs.PathError:
		return fmt.Sprintf("%s (%s)", userMessage(e.Err), e.Path)
	case *os.LinkError:
		return fmt.Sprintf("%s (%s → %s)", userMessage(e.Err), e.Old, e.New)
	case *os.SyscallError:
		return userMessage(e.Err)
	case *exec.Error:
		return fmt.Sprintf("Das Programm „%s“ konnte nicht gestartet werden.", e.Name)
	case *lib3mf.WrappedError:
		switch e.Code {
		case lib3mf.LIB3MF_ERROR_COULDNOTLOADLIBRARY, lib3mf.LIB3MF_ERROR_COULDNOTFINDLIBRARYEXPORT, lib3mf.LIB3MF_ERROR_INCOMPATIBLEBINARYVERSION:
			return "Die 3MF-Bibliothek konnte nicht geladen werden."
		}
		return fmt.Sprintf("Das 3MF-Modell konnte nicht verarbeitet werden (lib3mf-Fehler %d).", e.Code)
	case *json.SyntaxError, *json.UnmarshalTypeError:
		return "Die Daten haben ein ungültiges Format."
	case *strconv.NumError:
		return fmt.Sprintf("„%s“ ist kein gültiger Zahlenwert.", e.Num)
	}
	// Keep the context of wrapped app errors, e.g. a model check, a segment
	// number or the collection lock, when translating the underlying cause.
	if cause := errors.Unwrap(err); cause != nil {
		return strings.TrimSuffix(err.Error(), cause.Error()) + userMessage(cause)
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return "Dieser Name ist im Zielordner bereits vergeben."
	case errors.Is(err, fs.ErrNotExist):
		return "Die Datei oder der Ordner wurde nicht gefunden."
	case errors.Is(err, fs.ErrPermission):
		return "Der Zugriff wurde verweigert."
	case errors.Is(err, syscall.ENOSPC):
		return "Auf dem Laufwerk ist nicht genügend Speicherplatz frei."
	case errors.Is(err, syscall.EROFS):
		return "Das Laufwerk ist schreibgeschützt."
	case errors.Is(err, syscall.ENOTDIR):
		return "Der angegebene Pfad ist kein Ordner."
	case errors.Is(err, syscall.EISDIR):
		return "Der angegebene Pfad ist ein Ordner. Bitte eine Datei auswählen."
	case errors.Is(err, fs.ErrInvalid):
		return "Der angegebene Wert ist ungültig."
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "Die Daten sind unvollständig."
	case errors.Is(err, context.Canceled):
		return "Der Vorgang wurde abgebrochen."
	case errors.Is(err, context.DeadlineExceeded):
		return "Der Vorgang hat zu lange gedauert. Bitte erneut versuchen."
	}
	if code, ok := err.(syscall.Errno); ok {
		return fmt.Sprintf("Das Betriebssystem konnte den Vorgang nicht ausführen (Fehler %d).", code)
	}
	return err.Error()
}
