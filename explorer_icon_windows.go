package main

/*
#cgo LDFLAGS: -lshell32 -lole32 -luuid
#include <windows.h>
void refresh_explorer_icon(const WCHAR *path);
*/
import "C"

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Explorer can keep the previous icon when a portable EXE is replaced at the same path.
func refreshExplorerIcon(executable string) {
	path, err := windows.UTF16PtrFromString(executable)
	if err == nil {
		C.refresh_explorer_icon((*C.WCHAR)(unsafe.Pointer(path)))
	}
}
