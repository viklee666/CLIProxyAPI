package synthesizer

import (
	"strconv"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func (s *ConfigSynthesizer) synthesizeDecisionsKeys(ctx *SynthesisContext) []*coreauth.Auth {
	out := make([]*coreauth.Auth, 0, len(ctx.Config.DecisionsKey))
	for i, entry := range ctx.Config.DecisionsKey {
		auths := s.synthesizeGeminiKeyEntries(ctx, []config.GeminiKey{entry.GeminiKey}, entry.IDKind(), "decisions", "decisions-"+entry.Protocol, entry.Provider())
		for _, auth := range auths {
			auth.Attributes["config_index"] = strconv.Itoa(i)
			auth.Attributes["decisions_protocol"] = entry.Protocol
			auth.Attributes["decisions_auth_type"] = entry.AuthType
			out = append(out, auth)
		}
	}
	return out
}
