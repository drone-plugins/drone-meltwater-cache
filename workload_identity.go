package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/meltwater/drone-cache/storage/backend"
	"github.com/meltwater/drone-cache/storage/backend/gcs"
)

const (
	// Set by the Harness runtime only when the step was delivered a workload identity (K8s default_identity today).
	envWorkloadIdentityHandle = "HARNESS_WI_HANDLE"
	envWorkloadIdentityName   = "HARNESS_WI_IDENTITY_NAME"

	// addonHcliPath is where the K8s init step copies hcli (shared /addon volume); step containers do not always
	// have /addon/bin on PATH, so it is the fallback when hcli is not found on PATH.
	addonHcliPath = "/addon/bin/hcli"

	// defaultWorkloadIdentityName is seeded for OOTB steps that declared no identity; it must never change the
	// behavior of a step that did not configure GCP federation.
	defaultWorkloadIdentityName = "default_identity"
)

// hcliBinary returns the hcli executable to run: the one on PATH, else the addon copy.
func hcliBinary() string {
	if p, err := exec.LookPath("hcli"); err == nil {
		return p
	}

	return addonHcliPath
}

// mintWorkloadIdentityToken asks the in-pod broker (through hcli) for an OIDC token. The workload token never
// reaches this process; only the opaque handle does. Overridable for tests.
var mintWorkloadIdentityToken = func(ctx context.Context, name string) (string, error) {
	out, err := exec.CommandContext(ctx, hcliBinary(), "identity", "token", "--name", name).Output()
	if err != nil {
		return "", fmt.Errorf("hcli identity token failed for identity %q: %w", name, err)
	}

	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", fmt.Errorf("hcli identity token returned an empty token for identity %q", name)
	}

	return token, nil
}

// resolveGCSWorkloadIdentity fills the GCS OIDC token from the step's workload identity. It touches only the GCS
// backend config, so S3 and Azure (which share the oidc-token-id flag) are never affected. It is a no-op when
// the backend is not gcs, when no identity is delivered (both env values are required, so VM/Cloud and every
// step without default_identity are untouched), when a connector-minted token is already present, or when the
// default identity is delivered but the step did not configure GCP federation.
func resolveGCSWorkloadIdentity(ctx context.Context, backendName string, cfg *gcs.Config, handle, name string) error {
	if backendName != backend.GCS || handle == "" || name == "" || cfg.OIDCTokenID != "" {
		return nil
	}

	federationConfigured := cfg.PoolID != "" && cfg.ProviderID != "" && cfg.ProjectNumber != "" &&
		cfg.ServiceAccountEmail != ""
	if !federationConfigured {
		if name == defaultWorkloadIdentityName {
			return nil
		}

		return fmt.Errorf("workload identity %q is declared but the OIDC pool, provider, project number and "+
			"service account email are not all set", name)
	}

	token, err := mintWorkloadIdentityToken(ctx, name)
	if err != nil {
		// The platform only delivers the identity (and withholds the connector token) when this image is expected to
		// mint through it, so a failure here is a real error, not something to paper over with another auth flow.
		return fmt.Errorf("failed to mint token from workload identity %q: %w", name, err)
	}

	cfg.OIDCTokenID = token

	// Never log the token itself; the line only proves which auth path this step took.
	log.Printf("minted GCS OIDC token from workload identity %q", name)

	return nil
}

func resolveGCSWorkloadIdentityFromEnv(ctx context.Context, backendName string, cfg *gcs.Config) error {
	return resolveGCSWorkloadIdentity(
		ctx, backendName, cfg, os.Getenv(envWorkloadIdentityHandle), os.Getenv(envWorkloadIdentityName))
}
