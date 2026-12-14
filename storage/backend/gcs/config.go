package gcs

import (
	"fmt"
	"time"
)

// Config is a structure to store Cloud Storage backend configuration.
type Config struct {
	Bucket              string
	ACL                 string
	Encryption          string
	Endpoint            string
	APIKey              string
	JSONKey             string
	Timeout             time.Duration
	OIDCTokenID         string // OIDC releated fields
	ProjectNumber       string
	PoolID              string
	ProviderID          string
	ServiceAccountEmail string
}

const redacted = "<redacted>"

// redact hides credentials so the config can be logged (debug logs dump it) without leaking a live federation token.
func (c Config) redact() Config {
	if c.OIDCTokenID != "" {
		c.OIDCTokenID = redacted
	}

	if c.APIKey != "" {
		c.APIKey = redacted
	}

	if c.JSONKey != "" {
		c.JSONKey = redacted
	}

	return c
}

// String implements fmt.Stringer, used by %v and %+v. Credentials are redacted.
func (c Config) String() string {
	type plain Config // drops the methods so formatting does not recurse

	return fmt.Sprintf("%+v", plain(c.redact()))
}

// GoString implements fmt.GoStringer, used by %#v. Credentials are redacted.
func (c Config) GoString() string {
	type plain Config

	return fmt.Sprintf("%#v", plain(c.redact()))
}
