#include <windows.h>
#include <exdisp.h>
#include <servprov.h>
#include <shldisp.h>
#include <shlobj.h>

// Ask the desktop's Explorer to start the program, as if the user had
// launched it there. The program then inherits nothing from PrintShelf.
static HRESULT shell_execute(const WCHAR *file, const WCHAR *args, const WCHAR *dir) {
	IShellWindows *windows = NULL;
	HRESULT hr = CoCreateInstance(CLSID_ShellWindows, NULL, CLSCTX_LOCAL_SERVER, IID_IShellWindows, reinterpret_cast<void **>(&windows));
	if (FAILED(hr)) return hr;
	VARIANT empty;
	VariantInit(&empty);
	long hwnd = 0;
	IDispatch *desktop = NULL;
	hr = windows->FindWindowSW(&empty, &empty, SWC_DESKTOP, &hwnd, SWFO_NEEDDISPATCH, &desktop);
	windows->Release();
	if (hr == S_FALSE) hr = E_FAIL;
	if (FAILED(hr)) return hr;

	IServiceProvider *provider = NULL;
	hr = desktop->QueryInterface(IID_IServiceProvider, reinterpret_cast<void **>(&provider));
	desktop->Release();
	if (FAILED(hr)) return hr;
	IShellBrowser *browser = NULL;
	hr = provider->QueryService(SID_STopLevelBrowser, IID_IShellBrowser, reinterpret_cast<void **>(&browser));
	provider->Release();
	if (FAILED(hr)) return hr;
	IShellView *view = NULL;
	hr = browser->QueryActiveShellView(&view);
	browser->Release();
	if (FAILED(hr)) return hr;
	IDispatch *background = NULL;
	hr = view->GetItemObject(SVGIO_BACKGROUND, IID_IDispatch, reinterpret_cast<void **>(&background));
	view->Release();
	if (FAILED(hr)) return hr;
	IShellFolderViewDual *folderView = NULL;
	hr = background->QueryInterface(IID_IShellFolderViewDual, reinterpret_cast<void **>(&folderView));
	background->Release();
	if (FAILED(hr)) return hr;
	IDispatch *application = NULL;
	hr = folderView->get_Application(&application);
	folderView->Release();
	if (FAILED(hr)) return hr;
	IShellDispatch2 *shell = NULL;
	hr = application->QueryInterface(IID_IShellDispatch2, reinterpret_cast<void **>(&shell));
	application->Release();
	if (FAILED(hr)) return hr;

	BSTR program = SysAllocString(file);
	VARIANT arguments, directory, operation, show;
	VariantInit(&arguments);
	VariantInit(&directory);
	VariantInit(&operation);
	VariantInit(&show);
	arguments.vt = VT_BSTR;
	arguments.bstrVal = SysAllocString(args);
	directory.vt = VT_BSTR;
	directory.bstrVal = SysAllocString(dir);
	operation.vt = VT_BSTR;
	operation.bstrVal = SysAllocString(L"open");
	show.vt = VT_I4;
	show.lVal = SW_SHOWNORMAL;
	if (!program || !arguments.bstrVal || !directory.bstrVal || !operation.bstrVal) {
		hr = E_OUTOFMEMORY;
	} else {
		// Explorer may only bring the slicer to the front with permission.
		AllowSetForegroundWindow(ASFW_ANY);
		hr = shell->ShellExecute(program, arguments, directory, operation, show);
	}
	SysFreeString(program);
	VariantClear(&arguments);
	VariantClear(&directory);
	VariantClear(&operation);
	shell->Release();
	return hr;
}

extern "C" long start_via_explorer(const WCHAR *file, const WCHAR *args, const WCHAR *dir) {
	HRESULT init = CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
	if (FAILED(init) && init != RPC_E_CHANGED_MODE) return init;
	HRESULT hr = shell_execute(file, args, dir);
	if (SUCCEEDED(init)) CoUninitialize();
	return hr;
}
