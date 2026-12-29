package gcs

import (
	"fmt"
	"strings"
	"testing"
)

func TestConfigFormattingRedactsCredentials(t *testing.T) {
	c := Config{Bucket: "b", OIDCTokenID: "live-oidc-token", APIKey: "api-key", JSONKey: "json-key", PoolID: "pool"}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		out := fmt.Sprintf(verb, c)
		for _, secret := range []string{"live-oidc-token", "api-key", "json-key"} {
			if strings.Contains(out, secret) {
				t.Errorf("%s leaked %q: %s", verb, secret, out)
			}
		}

		if !strings.Contains(out, "b") || !strings.Contains(out, "pool") {
			t.Errorf("%s dropped non-sensitive fields: %s", verb, out)
		}
	}

	// Nested inside another struct, the way the plugin config is dumped.
	type wrapper struct{ GCS Config }
	if out := fmt.Sprintf("%#v", wrapper{GCS: c}); strings.Contains(out, "live-oidc-token") {
		t.Errorf("nested %%#v leaked the token: %s", out)
	}

	// The original must not be modified.
	if c.OIDCTokenID != "live-oidc-token" {
		t.Errorf("redaction mutated the config")
	}
}
