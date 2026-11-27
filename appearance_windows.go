package main

import "github.com/wailsapp/wails/v3/pkg/application"

func newMainWindow(app *application.App, options application.WebviewWindowOptions) *application.WebviewWindow {
	// Wails reapplies the selected DWM caption palette on system theme changes.
	// The native frame supplies the controls and handles high-contrast mode.
	light := &application.WindowTheme{
		TitleBarColour:  application.NewRGBPtr(250, 250, 250),
		TitleTextColour: application.NewRGBPtr(24, 24, 27),
	}
	dark := &application.WindowTheme{
		TitleBarColour:  application.NewRGBPtr(24, 24, 27),
		TitleTextColour: application.NewRGBPtr(244, 244, 245),
	}
	options.Windows.CustomTheme = application.ThemeSettings{
		LightModeActive: light, LightModeInactive: light,
		DarkModeActive: dark, DarkModeInactive: dark,
	}
	return app.Window.NewWithOptions(options)
}
