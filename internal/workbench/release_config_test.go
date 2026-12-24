package workbench

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestReleaseLicenseConfiguration(t *testing.T) {
	oldKey, endpoint := licensePublicKey, licenseEndpoint
	t.Cleanup(func() { licensePublicKey, licenseEndpoint = oldKey, endpoint })
	key := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("K", 32)))
	for _, tc := range []struct {
		name, embedded, expected, url string
		ok                            bool
	}{
		{"production", key, key, productionLicenseEndpoint, true},
		{"preview", "", "", productionLicenseEndpoint, false},
		{"invalid", "invalid", "invalid", productionLicenseEndpoint, false},
		{"mismatch", key, "different", productionLicenseEndpoint, false},
		{"test endpoint", key, key, "http://127.0.0.1:8791/v1/redeem", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			licensePublicKey, licenseEndpoint = tc.embedded, tc.url
			if (VerifyReleaseLicense(tc.expected) == nil) != tc.ok {
				t.Fatal("unexpected release configuration decision")
			}
		})
	}
}
