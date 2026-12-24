package turnguard

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestTurnGuardProtocols(t *testing.T) {
	for _, tc := range []struct {
		format                 translator.Format
		body, kept, checkpoint string
	}{
		{"openai", `{"messages":[{"role":"user","content":"start"},{"role":"assistant","tool_calls":[{"id":"old","function":{"name":"search"}}]},{"role":"tool","tool_call_id":"old","content":"ok"},{"role":"assistant","content":"recent"},{"role":"user","content":"continue"}]}`, "messages.2.content", "messages.1.content"},
		{"claude", `{"messages":[{"role":"user","content":"start"},{"role":"assistant","content":[{"type":"tool_use","id":"old","name":"search"}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"old","content":"ok"}]},{"role":"assistant","content":"recent"},{"role":"user","content":"continue"}]}`, "messages.1.content", "messages.0.content.1.text"},
		{"gemini", `{"contents":[{"role":"user","parts":[{"text":"start"}]},{"role":"model","parts":[{"functionCall":{"name":"search","id":"old"}}]},{"role":"user","parts":[{"functionResponse":{"id":"old","response":{"output":"ok"}}}]},{"role":"model","parts":[{"text":"recent"}]},{"role":"user","parts":[{"text":"continue"}]}]}`, "contents.1.parts.0.text", "contents.0.parts.1.text"},
		{"interactions", `{"input":[{"type":"user_input","content":"start"},{"type":"function_call","name":"search","id":"old"},{"type":"function_result","call_id":"old","result":"ok"},{"type":"model_output","content":"recent"},{"type":"user_input","content":"continue"}]}`, "input.2.content", "input.1.content.0.text"},
		{"openai-response", `{"input":[{"role":"user","content":"start"},{"type":"reasoning","encrypted_content":"private"},{"type":"function_call","name":"search","call_id":"old"},{"type":"function_call_output","call_id":"old","output":"ok"},{"role":"assistant","content":"recent"},{"role":"user","content":"continue"}]}`, "input.2.content", "input.1.content.0.text"},
	} {
		t.Run(tc.format.String(), func(t *testing.T) {
			cfg := config.TurnGuardConfig{Enabled: true, MaxTurns: 3, KeepRecentTurns: 1}
			body := []byte(tc.body)
			if out := Compact(body, tc.format, cfg); out != nil {
				t.Fatalf("below threshold: %s", out)
			}
			cfg.MaxTurns = 2
			out := Compact(body, tc.format, cfg)
			if !json.Valid(out) || ojson.GetBytes(out, tc.kept).String() != "recent" || !strings.Contains(ojson.GetBytes(out, tc.checkpoint).String(), "search") {
				t.Fatalf("unexpected compaction: %s", out)
			}
			if bytes.Contains(out, []byte(`"old"`)) || bytes.Contains(out, []byte("private")) || !bytes.Contains(out, []byte("continue")) || !bytes.Contains(out, []byte("start")) {
				t.Fatalf("lost user input or orphan tool: %s", out)
			}
			if next := Compact(out, tc.format, cfg); next != nil || string(body) != tc.body {
				t.Fatal("not idempotent or input mutated")
			}
		})
	}
}

func TestTurnGuardBudget(t *testing.T) {
	body := []byte(`{"model":"m","prompt_cache_key":"k","input":[{"role":"user","content":"start"},{"role":"assistant","content":"` + strings.Repeat("中文👋", 2000) + `"},{"role":"developer","content":"important"},{"role":"user","content":"goal"},{"role":"assistant","content":"recent"},{"role":"user","content":"latest"}]}`)
	cfg := config.TurnGuardConfig{Enabled: true, Mode: "handoff", TokenBudget: 500, FoldStep: 100, MaxDigestChars: 160, RotateCacheKey: true}
	out := Compact(body, "openai-response", cfg)
	summary := ojson.GetBytes(out, "input.1.content.0.text").String()
	if !utf8.Valid(out) || utf8.RuneCountInString(summary) > 160 || !strings.Contains(summary, "中文👋") || !strings.HasSuffix(summary, "</turn-guard-session-handoff>") || len(out) >= len(body) {
		t.Fatalf("bad digest %s", summary)
	}
	if ojson.GetBytes(out, "input.2.role").String() != "developer" || ojson.GetBytes(out, "prompt_cache_key").String() != "k-tg1" {
		t.Fatalf("bad settings: %s", out)
	}
	cfg.TokenBudget = len(body)
	if out := Compact(body, "openai-response", cfg); out != nil {
		t.Fatal("unexpected budget trigger")
	}
}

func TestTurnGuardStrideAndDisabled(t *testing.T) {
	pair := `{"role":"user","content":"query"},{"role":"assistant","content":"answer"},`
	for n, want := range map[int]int{4: 0, 5: 3, 6: 3, 7: 3, 8: 6} {
		body := []byte(`{"messages":[` + strings.Repeat(pair, n) + `{"role":"user","content":"latest"}]}`)
		cfg := config.TurnGuardConfig{MaxTurns: 5, KeepRecentTurns: 2}
		if out := Compact(body, "openai", cfg); out != nil {
			t.Fatal("enabled by default")
		}
		cfg.Enabled = true
		out := Compact(body, "openai", cfg)
		if want == 0 && out != nil || want != 0 && len(ojson.GetBytes(out, `messages.#(role=="assistant")#`).Array()) != n-want {
			t.Fatalf("turns %d: %s", n, out)
		}
	}
}

func BenchmarkTurnGuard(b *testing.B) {
	pair := `{"role":"user","content":"query"},{"role":"assistant","content":"` + strings.Repeat("sample text ", 400) + `"},`
	body := []byte(`{"messages":[` + strings.Repeat(pair, 100) + `{"role":"user","content":"latest"}]}`)
	for _, enabled := range []bool{false, true} {
		cfg := config.TurnGuardConfig{Enabled: enabled, MaxTurns: 85, KeepRecentTurns: 30}
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			if enabled {
				b.SetBytes(int64(len(body)))
			}
			for b.Loop() {
				Compact(body, "openai", cfg)
			}
		})
	}
}

func TestTurnGuardHandoffAndDelayedTools(t *testing.T) {
	body := []byte(`{"input":[{"role":"user","content":"start"},{"type":"custom_tool_call","call_id":"c1","name":"apply_patch","input":"*** Update File: main.go"},{"role":"user","content":"retain this correction"},{"role":"assistant","content":"` + strings.Repeat("z", 500) + `"},{"role":"user","content":"new task"},{"role":"assistant","content":"recent"},{"type":"custom_tool_call_output","call_id":"c1","output":"finished"},{"role":"user","content":"latest"}]}`)
	cfg := config.TurnGuardConfig{Enabled: true, MaxTurns: 3, KeepRecentTurns: 1, MaxDigestChars: 210, Mode: "handoff"}
	out := Compact(body, "openai-response", cfg)
	if !bytes.Contains(out, []byte("retain this correction")) || !bytes.Contains(out, []byte("main.go")) || bytes.Contains(out, []byte("c1")) || !bytes.Contains(out, []byte("recent")) {
		t.Fatalf("bad handoff: %s", out)
	}
}
