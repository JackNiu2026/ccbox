// Use the same GTK handlers and state as the desktop, without starting a VM or WebView.
#define main ccbox_desktop_main
#include "ccbox-desktop.c"
#undef main

static void settle(void) {
    gint64 end = g_get_monotonic_time() + 1200000;
    while (g_get_monotonic_time() < end) {
        while (g_main_context_iteration(NULL, FALSE)) {}
        g_usleep(10000);
    }
}

int main(int argc, char **argv) {
    gtk_init(&argc, &argv);
    app.window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    install_tray();
    g_signal_connect(app.window, "window-state-event", G_CALLBACK(visibility_changed), NULL);
    gtk_widget_show(app.window);
    settle();
    g_assert_false(gtk_status_icon_is_embedded(app.tray));
    gtk_window_iconify(GTK_WINDOW(app.window));
    settle();
    g_assert_true(gtk_widget_get_visible(app.window));
    g_assert_false(app.in_tray);
    g_assert_true(gdk_window_get_state(gtk_widget_get_window(app.window)) & GDK_WINDOW_STATE_ICONIFIED);
    restore_tray_window(app.tray, NULL);
    GError *error = NULL;
    GSubprocess *tray = g_subprocess_new(G_SUBPROCESS_FLAGS_NONE, &error, "trayer", NULL);
    g_assert_no_error(error);
    settle();
    g_assert_true(gtk_status_icon_is_embedded(app.tray));
    for (int i = 0; i < 2; i++) {
        gtk_window_iconify(GTK_WINDOW(app.window));
        settle();
        g_assert_true(app.in_tray);
        g_assert_false(gtk_widget_get_visible(app.window));
        if (i == 0) g_signal_emit_by_name(app.tray, "activate");
        else {
            g_subprocess_force_exit(tray);
            g_subprocess_wait(tray, NULL, &error);
            g_assert_no_error(error);
        }
        settle();
        g_print("restore %d: embedded=%d hidden=%d visible=%d\n", i, gtk_status_icon_is_embedded(app.tray), app.in_tray, gtk_widget_get_visible(app.window));
        g_assert_false(app.in_tray);
        g_assert_true(gtk_widget_get_visible(app.window));
        g_assert_false(gdk_window_get_state(gtk_widget_get_window(app.window)) & GDK_WINDOW_STATE_ICONIFIED);
    }
    g_object_unref(tray);
    g_clear_object(&app.tray);
    gtk_widget_destroy(app.window);
    g_print("PASS native GTK: taskbar fallback, tray activation, recovery after tray loss\n");
    return 0;
}
