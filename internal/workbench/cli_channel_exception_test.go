package workbench

import "testing"

func TestDiscoveryExceptionOnlyLogsKnownType(t *testing.T) {
	for input, want := range map[string]string{
		"Traceback:\nUnicodeDecodeError: private path":   " exception=UnicodeDecodeError",
		"json.decoder.JSONDecodeError: personal message": " exception=JSONDecodeError",
		"ValueError: name\nsecret: email":                "",
		"private path":                                   "",
		"":                                               "",
	} {
		if got := discoveryException([]byte(input)); got != want {
			t.Errorf("unexpected exception detail %q", got)
		}
	}
}
