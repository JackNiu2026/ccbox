package workbench

import (
	"time"

	"golang.org/x/sys/windows"
)

// Pass only a short, one-use loopback URL to the registered browser. Never put
// the signed gateway query in rundll32's command line or in the desktop WebView.
func openPagePay(target string) error {
	return openCheckoutRedirect(target, openBrowserURL, 12*time.Second)
}

func openBrowserURL(link string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	url, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
}
