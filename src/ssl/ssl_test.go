package ssl

import (
	"strings"
	"testing"
)

func TestDNSTimestampFailureMessageIsLocalized(t *testing.T) {
	for _, lang := range []string{"ar", "de", "en", "es", "fr", "it", "ja", "zh"} {
		t.Run(lang, func(t *testing.T) {
			message := dnsTimestampFailureMessage(lang, "shortner")
			if strings.Contains(message, "dns_timestamp_failed") || !strings.Contains(message, "shortner") {
				t.Fatalf("dnsTimestampFailureMessage(%q) = %q", lang, message)
			}
		})
	}
}
