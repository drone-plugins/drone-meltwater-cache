package main

import (
	"context"
	"errors"
	"testing"

	"github.com/meltwater/drone-cache/storage/backend"
	"github.com/meltwater/drone-cache/storage/backend/gcs"
)

func federated() *gcs.Config {
	return &gcs.Config{PoolID: "pool", ProviderID: "prov", ProjectNumber: "123", ServiceAccountEmail: "sa@x.iam"}
}

func stubMint(t *testing.T, token string, err error) *int {
	t.Helper()
	calls := 0
	orig := mintWorkloadIdentityToken
	mintWorkloadIdentityToken = func(context.Context, string) (string, error) {
		calls++
		return token, err
	}
	t.Cleanup(func() { mintWorkloadIdentityToken = orig })

	return &calls
}

func TestResolveGCSWorkloadIdentity_NoOps(t *testing.T) {
	cases := map[string]struct {
		backend, handle, name string
		cfg                   *gcs.Config
	}{
		"other backend s3":      {backend.S3, "h", "default_identity", federated()},
		"other backend azure":   {backend.Azure, "h", "default_identity", federated()},
		"no handle":             {backend.GCS, "", "default_identity", federated()},
		"no name":               {backend.GCS, "h", "", federated()},
		"default no federation": {backend.GCS, "h", "default_identity", &gcs.Config{}},
	}
	for n, tc := range cases {
		t.Run(n, func(t *testing.T) {
			calls := stubMint(t, "tok", nil)
			if err := resolveGCSWorkloadIdentity(context.Background(), tc.backend, tc.cfg, tc.handle, tc.name); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if *calls != 0 || tc.cfg.OIDCTokenID != "" {
				t.Fatalf("expected no-op, calls=%d token=%q", *calls, tc.cfg.OIDCTokenID)
			}
		})
	}
}

func TestResolveGCSWorkloadIdentity_KeepsConnectorToken(t *testing.T) {
	calls := stubMint(t, "tok", nil)
	cfg := federated()
	cfg.OIDCTokenID = "connector"
	if err := resolveGCSWorkloadIdentity(context.Background(), backend.GCS, cfg, "h", "default_identity"); err != nil {
		t.Fatal(err)
	}
	if *calls != 0 || cfg.OIDCTokenID != "connector" {
		t.Fatalf("connector token must win, calls=%d token=%q", *calls, cfg.OIDCTokenID)
	}
}

func TestResolveGCSWorkloadIdentity_Mints(t *testing.T) {
	stubMint(t, "minted", nil)
	cfg := federated()
	if err := resolveGCSWorkloadIdentity(context.Background(), backend.GCS, cfg, "h", "default_identity"); err != nil {
		t.Fatal(err)
	}
	if cfg.OIDCTokenID != "minted" {
		t.Fatalf("got %q", cfg.OIDCTokenID)
	}
}

func TestResolveGCSWorkloadIdentity_Errors(t *testing.T) {
	stubMint(t, "", errors.New("boom"))
	if err := resolveGCSWorkloadIdentity(context.Background(), backend.GCS, federated(), "h", "default_identity"); err == nil {
		t.Fatal("mint failure must be a hard error")
	}
	if err := resolveGCSWorkloadIdentity(context.Background(), backend.GCS, &gcs.Config{}, "h", "named"); err == nil {
		t.Fatal("named identity without federation params must error")
	}
}
