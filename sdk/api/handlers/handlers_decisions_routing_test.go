package handlers

import (
	"slices"
	"testing"
)

func TestDecisionsEntryProtocolExcludesIncompatibleProviders(t *testing.T) {
	providers := []string{"openai-compatible-custom", "gemini", "decisions-openai", "decisions-typesafe", "decisions-gemini"}
	for _, protocol := range []string{"decisions-openai", "decisions-typesafe", "decisions-gemini"} {
		got := adjustExecutionProvidersForEntryProtocol(protocol, providers)
		if !slices.Equal(got, []string{protocol}) {
			t.Errorf("%s selected providers %v", protocol, got)
		}
	}
	if got := adjustExecutionProvidersForEntryProtocol("decisions-openai", []string{"gemini", "decisions-gemini"}); len(got) != 0 {
		t.Errorf("Decisions selected incompatible providers: %v", got)
	}
	if got := adjustExecutionProvidersForEntryProtocol("openai", providers); !slices.Equal(got, []string{"openai-compatible-custom", "gemini"}) {
		t.Errorf("chat selected Decisions providers: %v", got)
	}
}
