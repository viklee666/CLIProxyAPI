package synthesizer

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/clienterror"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestConfigRequestLimitsEveryProvider(t *testing.T) {
	limits := config.RequestLimits{ConcurrencyLimit: 2, RPMLimit: 15}
	cfg := &config.Config{
		GeminiKey:           []config.GeminiKey{{APIKey: "gemini", RequestLimits: limits}},
		InteractionsKey:     []config.GeminiKey{{APIKey: "interactions", RequestLimits: limits}},
		ClaudeKey:           []config.ClaudeKey{{APIKey: "claude", RequestLimits: limits}},
		CodexKey:            []config.CodexKey{{APIKey: "codex", BaseURL: "https://example.com", RequestLimits: limits}},
		XAIKey:              []config.XAIKey{{APIKey: "xai", RequestLimits: limits}},
		MetaKey:             []config.MetaKey{{APIKey: "meta", RequestLimits: limits}},
		VertexCompatAPIKey:  []config.VertexCompatKey{{APIKey: "vertex", RequestLimits: limits}},
		OpenAICompatibility: []config.OpenAICompatibility{{Name: "custom", BaseURL: "https://example.com", RequestLimits: limits, APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "first"}, {APIKey: "second"}}}},
	}
	auths, errSynthesize := NewConfigSynthesizer().Synthesize(&SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: NewStableIDGenerator()})
	if errSynthesize != nil {
		t.Fatal(errSynthesize)
	}
	if len(auths) != 9 {
		t.Fatalf("auth count = %d, want 9", len(auths))
	}
	for _, auth := range auths {
		if got := auth.RequestLimits(); got != limits {
			t.Errorf("%s limits = %+v, want %+v", auth.Provider, got, limits)
		}
	}
	firstGroup := auths[6].Attributes["request_limit_group"]
	secondGroup := auths[7].Attributes["request_limit_group"]
	if firstGroup == "" || firstGroup != secondGroup {
		t.Fatal("OpenAI keys do not share provider admission group")
	}
}

type limitTestGroups map[string]int64

func (groups limitTestGroups) ResolveCredentialAccess(index string, ids []int64, _, _ bool) (bool, int, bool) {
	return len(ids) == 1 && groups[index] == ids[0], 10, true
}

type groupedLimitTestExecutor struct {
	coreauth.ProviderExecutor
	provider string
	streams  chan chan executor.StreamChunk
	counts   atomic.Int32
}

func (e *groupedLimitTestExecutor) Identifier() string { return e.provider }

func (e *groupedLimitTestExecutor) ExecuteStream(context.Context, *coreauth.Auth, executor.Request, executor.Options) (*executor.StreamResult, error) {
	chunks := make(chan executor.StreamChunk, 1)
	chunks <- executor.StreamChunk{Payload: []byte("data: started\n\n")}
	e.streams <- chunks
	return &executor.StreamResult{Chunks: chunks}, nil
}

func (e *groupedLimitTestExecutor) CountTokens(context.Context, *coreauth.Auth, executor.Request, executor.Options) (executor.Response, error) {
	e.counts.Add(1)
	return executor.Response{}, nil
}

func TestGroupedClientProviderRequestLimits(t *testing.T) {
	const contenders = 24
	cfg, err := config.ParseConfigBytes([]byte(`openai-compatibility:
  - name: limited-pool
    base-url: https://example.invalid/v1
    concurrency-limit: 3
    rpm-limit: 4
    api-key-entries:
      - api-key: first
      - api-key: second
    models:
      - name: grouped-limit-test
`))
	if err != nil {
		t.Fatal(err)
	}
	auths, err := NewConfigSynthesizer().Synthesize(&SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: NewStableIDGenerator()})
	if err != nil || len(auths) != 2 {
		t.Fatalf("synthesized %d credentials: %v", len(auths), err)
	}
	manager := coreauth.NewManager(nil, nil, nil)
	manager.SetConfig(cfg)
	upstream := &groupedLimitTestExecutor{provider: auths[0].Provider, streams: make(chan chan executor.StreamChunk, contenders)}
	manager.RegisterExecutor(upstream)
	groups := limitTestGroups{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := executor.Request{Model: "grouped-limit-test"}
	providers := []string{upstream.provider}
	for i, auth := range auths {
		if _, err := manager.Register(ctx, auth); err != nil {
			t.Fatal(err)
		}
		groups[auth.Index] = int64(i + 1)
		registry.GetGlobalRegistry().RegisterClient(auth.ID, auth.Provider, []*registry.ModelInfo{{ID: req.Model}})
		t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(auth.ID) })
		manager.RefreshSchedulerEntry(auth.ID)
	}
	manager.SetCredentialGroupResolver(groups)
	options := func(i int) executor.Options {
		return executor.Options{Metadata: map[string]any{
			executor.ClientKeyIDMetadataKey:    fmt.Sprintf("client-%d", i),
			executor.ClientGroupIDsMetadataKey: strconv.Itoa(i%2 + 1),
		}}
	}
	type result struct {
		stream *executor.StreamResult
		err    error
	}
	start := make(chan struct{})
	results := make(chan result, contenders)
	for i := range contenders {
		go func() {
			<-start
			stream, err := manager.ExecuteStream(ctx, providers, req, options(i))
			results <- result{stream, err}
		}()
	}
	close(start)
	var streams []*executor.StreamResult
	for range contenders {
		r := <-results
		if r.err != nil {
			if clienterror.HTTPStatusFromErrorOr(r.err, 0) != http.StatusTooManyRequests {
				t.Errorf("grouped request: got %v, want HTTP 429", r.err)
			}
		} else {
			streams = append(streams, r.stream)
		}
	}
	if got := len(upstream.streams); got != 3 || len(streams) != 3 {
		t.Errorf("%d upstream starts, %d admitted streams; want exactly 3 of 24", got, len(streams))
	}
	if _, err := manager.ExecuteCount(ctx, providers, req, executor.Options{}); clienterror.HTTPStatusFromErrorOr(err, 0) != http.StatusTooManyRequests {
		t.Errorf("admin while grouped streams are active: got %v, want HTTP 429", err)
	}
	close(upstream.streams)
	for chunks := range upstream.streams {
		close(chunks)
	}
	for _, stream := range streams {
		for range stream.Chunks {
		}
	}
	if _, err := manager.ExecuteCount(ctx, providers, req, executor.Options{}); err != nil {
		t.Fatalf("admin after streams close: %v", err)
	}
	if _, err := manager.ExecuteCount(ctx, providers, req, options(42)); clienterror.HTTPStatusFromErrorOr(err, 0) != http.StatusTooManyRequests {
		t.Errorf("grouped caller after four shared starts: got %v, want HTTP 429", err)
	}
	if got := upstream.counts.Load(); got != 1 {
		t.Errorf("upstream counts = %d, want 1", got)
	}
}
