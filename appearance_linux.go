package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

#define DARK_SETTING "gtk-application-prefer-dark-theme"
#define APPEARANCE "org.freedesktop.appearance"
#define SCHEME "color-scheme"

// GTK 4.20 added the system colour scheme to GtkSettings. On older
// versions WebKitGTK uses this application-local preference instead.
static void set_gtk_scheme(GtkSettings *gtk, guint32 scheme) {
	if (scheme == 1 || scheme == 2)
		g_object_set(gtk, DARK_SETTING, scheme == 1, NULL);
	else
		gtk_settings_reset_property(gtk, DARK_SETTING);
}

static void gnome_scheme_changed(GSettings *settings, const char *key, GtkSettings *gtk) {
	set_gtk_scheme(gtk, g_settings_get_enum(settings, key));
}

static void follow_gnome_scheme(GtkSettings *gtk) {
	GSettingsSchemaSource *source = g_settings_schema_source_get_default();
	if (!source)
		return;
	g_autoptr(GSettingsSchema) schema = g_settings_schema_source_lookup(source, "org.gnome.desktop.interface", TRUE);
	if (!schema || !g_settings_schema_has_key(schema, SCHEME))
		return;

	GSettings *settings = g_settings_new_full(schema, NULL, NULL);
	g_signal_connect_object(settings, "changed::" SCHEME, G_CALLBACK(gnome_scheme_changed), gtk, 0);
	g_object_set_data_full(G_OBJECT(gtk), "printshelf-gnome-scheme", settings, g_object_unref);
	gnome_scheme_changed(settings, SCHEME, gtk);
}

static void apply_portal_scheme(GtkSettings *gtk, GVariant *value) {
	if (!g_variant_is_of_type(value, G_VARIANT_TYPE_UINT32))
		return;
	// Once the desktop portal supplies a preference, it owns updates.
	g_object_set_data(G_OBJECT(gtk), "printshelf-gnome-scheme", NULL);
	set_gtk_scheme(gtk, g_variant_get_uint32(value));
}

static void portal_signal(GDBusProxy *proxy, const char *sender, const char *signal, GVariant *params, GtkSettings *gtk) {
	if (!g_str_equal(signal, "SettingChanged") || !g_variant_is_of_type(params, G_VARIANT_TYPE("(ssv)")))
		return;
	const char *group, *key;
	g_autoptr(GVariant) value = NULL;
	g_variant_get(params, "(&s&sv)", &group, &key, &value);
	if (g_str_equal(group, APPEARANCE) && g_str_equal(key, SCHEME))
		apply_portal_scheme(gtk, value);
}

static void portal_read(GObject *source, GAsyncResult *result, gpointer gtk) {
	g_autoptr(GVariant) reply = g_dbus_proxy_call_finish(G_DBUS_PROXY(source), result, NULL);
	if (!reply || !g_variant_is_of_type(reply, G_VARIANT_TYPE("(v)")))
		return;
	g_autoptr(GVariant) value = NULL;
	g_variant_get(reply, "(v)", &value);
	// Settings.Read can wrap the actual integer in a second variant.
	if (g_variant_is_of_type(value, G_VARIANT_TYPE_VARIANT)) {
		g_autoptr(GVariant) inner = g_variant_get_variant(value);
		apply_portal_scheme(gtk, inner);
	} else {
		apply_portal_scheme(gtk, value);
	}
}

static void portal_ready(GObject *source, GAsyncResult *result, gpointer gtk) {
	GDBusProxy *proxy = g_dbus_proxy_new_for_bus_finish(result, NULL);
	if (!proxy)
		return;
	g_signal_connect_object(proxy, "g-signal", G_CALLBACK(portal_signal), gtk, 0);
	g_object_set_data_full(G_OBJECT(gtk), "printshelf-portal-scheme", proxy, g_object_unref);
	g_dbus_proxy_call(proxy, "Read", g_variant_new("(ss)", APPEARANCE, SCHEME),
		G_DBUS_CALL_FLAGS_NONE, 2000, NULL, portal_read, gtk);
}

static void follow_system_scheme(void) {
	GtkSettings *gtk = gtk_settings_get_default();
	if (!gtk || g_object_class_find_property(G_OBJECT_GET_CLASS(gtk), "gtk-interface-color-scheme"))
		return;

	follow_gnome_scheme(gtk);
	g_dbus_proxy_new_for_bus(G_BUS_TYPE_SESSION, G_DBUS_PROXY_FLAGS_DO_NOT_LOAD_PROPERTIES, NULL,
		"org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop",
		"org.freedesktop.portal.Settings", NULL, portal_ready, gtk);
}

static void update_header_scheme(GtkSettings *settings, GParamSpec *changed, GtkWidget *header) {
	gboolean dark = FALSE;
	if (g_object_class_find_property(G_OBJECT_GET_CLASS(settings), "gtk-interface-color-scheme")) {
		// GTK_INTERFACE_COLOR_SCHEME_DARK (GTK 4.20); also build against 4.18.
		int scheme;
		g_object_get(settings, "gtk-interface-color-scheme", &scheme, NULL);
		dark = scheme == 2;
	} else {
		g_object_get(settings, DARK_SETTING, &dark, NULL);
	}
	if (dark)
		gtk_widget_add_css_class(header, "dark");
	else
		gtk_widget_remove_css_class(header, "dark");
}

static void install_titlebar(GtkWindow *window) {
	GtkWidget *header = gtk_header_bar_new();
	gtk_widget_add_css_class(header, "printshelf-titlebar");
	gtk_window_set_titlebar(window, header);

	g_autoptr(GtkCssProvider) style = gtk_css_provider_new();
	gtk_css_provider_load_from_string(style,
		"headerbar.printshelf-titlebar { background-image: none; background-color: #fafafa; color: #18181b; }"
		"headerbar.printshelf-titlebar.dark { background-color: #18181b; color: #f4f4f5; }"
	);
	gtk_style_context_add_provider_for_display(gtk_widget_get_display(header),
		GTK_STYLE_PROVIDER(style), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);

	GtkSettings *settings = gtk_widget_get_settings(header);
	const char *signal = g_object_class_find_property(G_OBJECT_GET_CLASS(settings), "gtk-interface-color-scheme")
		? "notify::gtk-interface-color-scheme" : "notify::" DARK_SETTING;
	g_signal_connect_object(settings, signal, G_CALLBACK(update_header_scheme), header, 0);
	update_header_scheme(settings, NULL, header);
}
*/
import "C"

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func newMainWindow(app *application.App, options application.WebviewWindowOptions) *application.WebviewWindow {
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() { C.follow_system_scheme() })
	})
	// Set the native GTK header before mapping the window, including on X11.
	options.Hidden = true
	window := app.Window.NewWithOptions(options)
	show := sync.OnceFunc(func() {
		application.InvokeAsync(func() {
			if native := window.NativeWindow(); native != nil {
				C.install_titlebar((*C.GtkWindow)(native))
				window.Show()
			}
		})
	})
	window.OnWindowEvent(events.Linux.WindowLoadStarted, func(*application.WindowEvent) { show() })
	return window
}
