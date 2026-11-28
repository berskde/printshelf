package main

/*
#cgo LDFLAGS: -lole32 -loleaut32 -luuid -lshell32 -luser32
#include <windows.h>
long start_via_explorer(const WCHAR *file, const WCHAR *args, const WCHAR *dir);
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// startSlicer lets Explorer start the slicer. Anycubic Slicer Next stays
// unusable when PrintShelf is its parent process, but works when started
// from Explorer or Fusion, also while PrintShelf runs.
func startSlicer(slicer, file string) error {
	if _, err := os.Stat(slicer); err != nil {
		return err
	}
	err := startViaExplorer(slicer, file)
	if err == nil {
		return nil
	}
	log.Printf("Slicer über den Explorer starten: %v", err)
	return execSlicer(slicer, file)
}

func startViaExplorer(slicer, file string) error {
	program, err := windows.UTF16PtrFromString(slicer)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(windows.EscapeArg(file))
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(slicer))
	if err != nil {
		return err
	}
	// COM keeps its apartment on the calling OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr := C.start_via_explorer((*C.WCHAR)(unsafe.Pointer(program)), (*C.WCHAR)(unsafe.Pointer(args)), (*C.WCHAR)(unsafe.Pointer(dir))); hr < 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(hr))
	}
	return nil
}

func execSlicer(slicer, file string) error {
	cmd := exec.Command(slicer, file)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
