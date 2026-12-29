/* Included by the desktop host. Only the local ticket fetch uses the desktop
 * session. The payment page gets a fresh WebKit context with no native bridge. */
#include <libsoup/soup.h>

typedef struct {
    PendingReply *pending;
    SoupMessage *message;
    GCancellable *cancel;
    char *local;
} CheckoutFetch;
static GtkWidget *checkout_window;
static GCancellable *checkout_cancel;
static char *checkout_ticket;

static gboolean checkout_token(const char *value) {
    return strlen(value) == 64 && strspn(value, "0123456789abcdefABCDEF") == 64;
}
static gboolean checkout_allowed(const char *uri) {
    return uri && (g_str_has_prefix(uri, "https://openapi.alipay.com/") ||
                   g_str_has_prefix(uri, "https://cashier.alipay.com/") ||
                   g_str_has_prefix(uri, "https://excashier.alipay.com/") ||
                   g_str_has_prefix(uri, "https://render.alipay.com/"));
}
static char *checkout_gateway(const char *html) {
    const char *src = strstr(html, " src=\"");
    if (!src || strstr(src + 6, " src=\"")) return NULL;
    src += 6;
    const char *end = strchr(src, '"');
    if (!end || !g_str_has_prefix(src, "https://openapi.alipay.com/gateway.do?")) return NULL;
    g_autofree char *escaped = g_strndup(src, end - src);
    g_auto(GStrv) parts = g_strsplit(escaped, "&amp;", -1);
    char *target = g_strjoinv("&", parts);
    if (strlen(target) > 4096 || strpbrk(target, "#\r\n\t ") || !checkout_allowed(target))
        g_clear_pointer(&target, g_free);
    return target;
}
static void checkout_reset(void) {
    checkout_window = NULL;
    if (checkout_cancel) g_cancellable_cancel(checkout_cancel);
    g_clear_object(&checkout_cancel);
    g_clear_pointer(&checkout_ticket, g_free);
}
static void checkout_close(void) {
    if (checkout_window) gtk_widget_destroy(checkout_window);
    else checkout_reset();
}
static gboolean checkout_policy(WebKitWebView *view, WebKitPolicyDecision *decision,
                                WebKitPolicyDecisionType type, gpointer data) {
    (void)view; (void)data;
    const char *uri = NULL;
    if (type == WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) {
        WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
        uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
    } else if (type == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) {
        WebKitResponsePolicyDecision *d = WEBKIT_RESPONSE_POLICY_DECISION(decision);
        if (!webkit_response_policy_decision_is_main_frame_main_resource(d)) return FALSE;
        WebKitURIResponse *response = webkit_response_policy_decision_get_response(d);
        guint status = webkit_uri_response_get_status_code(response);
        if (webkit_response_policy_decision_is_mime_type_supported(d) && status >= 200 && status < 400)
            uri = webkit_uri_response_get_uri(response);
    }
    if (checkout_allowed(uri)) return FALSE;
    webkit_policy_decision_ignore(decision);
    return TRUE;
}
static gboolean checkout_deny(WebKitWebView *view, WebKitPermissionRequest *request, gpointer data) {
    (void)view; (void)data;
    webkit_permission_request_deny(request);
    return TRUE;
}
static gboolean checkout_no_upload(WebKitWebView *view, WebKitFileChooserRequest *request, gpointer data) {
    (void)view; (void)data;
    webkit_file_chooser_request_cancel(request);
    return TRUE;
}
static gboolean checkout_failed(WebKitWebView *view, WebKitLoadEvent event, const char *url, GError *error, gpointer data) {
    (void)view; (void)event; (void)url; (void)error;
    gtk_window_set_title(GTK_WINDOW(data), "加载失败，请关闭窗口后重试或选择浏览器支付");
    return TRUE;
}
static void checkout_show(const char *target) {
    GtkWidget *window = checkout_window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), "CCBox · 支付宝扫码支付");
    gtk_window_set_default_size(GTK_WINDOW(window), 380, 390);
    gtk_window_set_transient_for(GTK_WINDOW(window), GTK_WINDOW(app.window));
    gtk_window_set_destroy_with_parent(GTK_WINDOW(window), TRUE);
    gtk_window_set_position(GTK_WINDOW(window), GTK_WIN_POS_CENTER_ON_PARENT);
    g_signal_connect(window, "destroy", G_CALLBACK(checkout_reset), NULL);
    WebKitWebContext *context = webkit_web_context_new_ephemeral();
    g_signal_connect(context, "download-started", G_CALLBACK(deny_download), NULL);
    WebKitWebView *view = WEBKIT_WEB_VIEW(webkit_web_view_new_with_context(context));
    g_object_unref(context);
    webkit_settings_set_javascript_can_open_windows_automatically(webkit_web_view_get_settings(view), FALSE);
    g_signal_connect(view, "decide-policy", G_CALLBACK(checkout_policy), NULL);
    g_signal_connect(view, "permission-request", G_CALLBACK(checkout_deny), NULL);
    g_signal_connect(view, "run-file-chooser", G_CALLBACK(checkout_no_upload), NULL);
    g_signal_connect_object(view, "load-failed", G_CALLBACK(checkout_failed), window, 0);
    gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(view));
    gtk_widget_show_all(window);
    if (target) webkit_web_view_load_uri(view, target);
}
static void checkout_finish(CheckoutFetch *fetch, const char *target) {
    gboolean ok = target && !g_cancellable_is_cancelled(fetch->cancel) && fetch->cancel == checkout_cancel;
    if (ok) checkout_show(target);
    else if (fetch->cancel == checkout_cancel) checkout_reset();
    reply_json(fetch->pending->reply, fetch->pending->context, ok ? "true" : "false");
    pending_free(fetch->pending);
    g_clear_object(&fetch->message);
    g_object_unref(fetch->cancel);
    g_free(fetch->local);
    g_free(fetch);
}
static void checkout_response(GObject *source, GAsyncResult *result, gpointer data) {
    CheckoutFetch *fetch = data;
    g_autoptr(GBytes) body = soup_session_send_and_read_finish(SOUP_SESSION(source), result, NULL);
    SoupMessageHeaders *headers = soup_message_get_response_headers(fetch->message);
    g_autofree char *target = NULL;
    if (body && soup_message_get_status(fetch->message) == SOUP_STATUS_OK &&
        !g_strcmp0(soup_message_headers_get_content_type(headers, NULL), "text/html") &&
        g_bytes_get_size(body) > 0 && g_bytes_get_size(body) <= 16384) {
        g_autofree char *html = g_strndup(g_bytes_get_data(body, NULL), g_bytes_get_size(body));
        target = checkout_gateway(html);
    }
    checkout_finish(fetch, target);
}
static void checkout_cookies(GObject *source, GAsyncResult *result, gpointer data) {
    CheckoutFetch *fetch = data;
    GList *cookies = webkit_cookie_manager_get_cookies_finish(WEBKIT_COOKIE_MANAGER(source), result, NULL);
    g_autofree char *name = g_strdup_printf("cage_session_%d", app.port);
    g_autofree char *desktop = g_strconcat(name, "-desktop", NULL);
    GString *line = g_string_new(NULL);
    for (GList *p = cookies; p; p = p->next) {
        SoupCookie *c = p->data;
        const char *key = soup_cookie_get_name(c);
        if (soup_cookie_get_http_only(c) && (!strcmp(name, key) || !strcmp(desktop, key)))
            g_string_append_printf(line, "%s%s=%s", line->len ? "; " : "", key, soup_cookie_get_value(c));
    }
    g_list_free_full(cookies, (GDestroyNotify)soup_cookie_free);
    if (!line->len || g_cancellable_is_cancelled(fetch->cancel)) {
        g_string_free(line, TRUE);
        checkout_finish(fetch, NULL);
        return;
    }
    fetch->message = soup_message_new("GET", fetch->local);
    soup_message_set_flags(fetch->message, SOUP_MESSAGE_NO_REDIRECT);
    soup_message_headers_replace(soup_message_get_request_headers(fetch->message), "Cookie", line->str);
    g_string_free(line, TRUE);
    g_autoptr(SoupSession) session = soup_session_new();
    soup_session_set_proxy_resolver(session, NULL);
    soup_session_set_timeout(session, 8);
    soup_session_send_and_read_async(session, fetch->message, G_PRIORITY_DEFAULT, fetch->cancel, checkout_response, fetch);
}
static void checkout_request(JsonObject *request, WebKitScriptMessageReply *reply, JSCContext *context) {
    const char *ticket = text_member(request, "ticket"), *connection = text_member(request, "connection_id");
    const char *op = text_member(request, "operation");
    if (CAGE_CLIENT_ONLY || !checkout_token(ticket) || !checkout_token(connection)) {
        reply_json(reply, context, "false");
    } else if (!strcmp(op, "close")) {
        if (!g_strcmp0(ticket, checkout_ticket)) checkout_close();
        reply_json(reply, context, "true");
    } else if (strcmp(op, "open") || !gtk_widget_get_visible(app.window)) {
        reply_json(reply, context, "false");
    } else if (!g_strcmp0(ticket, checkout_ticket)) {
        if (checkout_window) gtk_window_present(GTK_WINDOW(checkout_window));
        reply_json(reply, context, "true");
    } else {
        checkout_close();
        checkout_ticket = g_strdup(ticket);
        checkout_cancel = g_cancellable_new();
        CheckoutFetch *fetch = g_new0(CheckoutFetch, 1);
        fetch->pending = pending_reply(reply, context);
        fetch->cancel = g_object_ref(checkout_cancel);
        fetch->local = g_strdup_printf("http://localhost:%d/api/account/alipay-frame/%s?connection=%s", app.port, ticket, connection);
        WebKitCookieManager *jar = webkit_web_context_get_cookie_manager(webkit_web_view_get_context(app.web));
        webkit_cookie_manager_get_cookies(jar, fetch->local, fetch->cancel, checkout_cookies, fetch);
    }
}
