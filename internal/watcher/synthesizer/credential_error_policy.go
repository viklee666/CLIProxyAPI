package synthesizer

import "github.com/router-for-me/CLIProxyAPI/v7/internal/config"

func addErrorPolicyToMetadata(policy *config.CredentialErrorPolicy, metadata map[string]any) {
	if policy != nil {
		metadata["error_policy"] = policy
	}
}
