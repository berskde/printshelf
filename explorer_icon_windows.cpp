#include <windows.h>
#include <shlobj.h>
#include <string.h>

static BOOL file_identity(const WCHAR *path, FILE_ID_INFO *id) {
	HANDLE file = CreateFileW(path, FILE_READ_ATTRIBUTES,
		FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, NULL, OPEN_EXISTING, 0, NULL);
	if (file == INVALID_HANDLE_VALUE) return FALSE;
	BOOL ok = GetFileInformationByHandleEx(file, FileIdInfo, id, sizeof(*id));
	CloseHandle(file);
	return ok;
}

static BOOL same_icon_source(const WCHAR *path, const WCHAR *source) {
	if (CompareStringOrdinal(path, -1, source, -1, TRUE) == CSTR_EQUAL) return TRUE;
	// The shell can return a short name or the UNC path of a mapped drive.
	FILE_ID_INFO a, b;
	const FILE_ID_128 unknown{};
	return file_identity(path, &a) && file_identity(source, &b)
		&& a.VolumeSerialNumber == b.VolumeSerialNumber
		&& memcmp(&a.FileId, &unknown, sizeof(unknown)) != 0
		&& memcmp(&a.FileId, &b.FileId, sizeof(a.FileId)) == 0;
}

static void refresh_item_image(PCIDLIST_ABSOLUTE item, const WCHAR *path) {
	IShellFolder *folder;
	PCUITEMID_CHILD child;
	if (FAILED(SHBindToParent(item, IID_IShellFolder, reinterpret_cast<void **>(&folder), &child))) return;
	IExtractIconW *extractor;
	HRESULT hr = folder->GetUIObjectOf(NULL, 1, &child, IID_IExtractIconW, NULL, reinterpret_cast<void **>(&extractor));
	folder->Release();
	if (FAILED(hr)) return;

	WCHAR source[32768] = {};
	int index;
	UINT flags;
	hr = extractor->GetIconLocation(GIL_FORSHELL, source, ARRAYSIZE(source), &index, &flags);
	extractor->Release();
	if (hr != S_OK || !source[0] || (flags & GIL_PERCLASS)) return;
	// Some handlers use an opaque cache key instead of a path. Only the
	// per-instance flag identifies such a key as belonging to this file.
	if (flags & GIL_NOTFILENAME) {
		if (!(flags & GIL_PERINSTANCE)) return;
	} else if (!same_icon_source(path, source)) {
		return;
	}

	SHFILEINFOW image{};
	if (SHGetFileInfoW(reinterpret_cast<LPCWSTR>(item), 0, &image, sizeof(image), SHGFI_PIDL | SHGFI_SYSICONINDEX)
			&& image.iIcon > 0) {
		SHUpdateImageW(source, index, flags, image.iIcon);
	}
}

extern "C" void refresh_explorer_icon(const WCHAR *path) {
	HRESULT hr = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
	if (FAILED(hr) && hr != RPC_E_CHANGED_MODE) return;

	PIDLIST_ABSOLUTE item = NULL;
	if (SUCCEEDED(SHParseDisplayName(path, NULL, &item, 0, NULL))) {
		refresh_item_image(item, path);
		SHChangeNotify(SHCNE_UPDATEITEM, SHCNF_IDLIST | SHCNF_FLUSHNOWAIT, item, NULL);
		CoTaskMemFree(item);
	}
	if (SUCCEEDED(hr)) CoUninitialize();
}
