// Package turnguard builds stateless, provider-local conversation checkpoints.
// Adapted from https://github.com/q80480305/xingchi-turn-guard (see LICENSE).
package turnguard

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
	log "github.com/sirupsen/logrus"
)

// Compact returns nil for an unchanged request. No history is shared across attempts.
func Compact(body []byte, format translator.Format, raw any) []byte {
	cfg, ok := raw.(config.TurnGuardConfig)
	if !ok {
		// Metadata may have passed through JSON storage or remote selection.
		data, err := json.Marshal(raw)
		if err != nil || json.Unmarshal(data, &cfg) != nil {
			return nil
		}
	}
	if !cfg.Enabled || cfg.Validate() != nil {
		return nil
	}
	if cfg.MaxTurns == 0 && (len(body)+2)/3 <= cfg.TokenBudget {
		return nil
	}
	if !ojson.ValidBytes(body) {
		return nil
	}
	if cfg.MaxDigestChars == 0 {
		cfg.MaxDigestChars = 18000
	}
	cfg.KeepRecentTurns = max(1, cfg.KeepRecentTurns)
	root := ojson.ParseBytes(body)
	path := "messages"
	switch {
	case root.Get("input").IsArray():
		path = "input"
	case root.Get("contents").IsArray():
		path = "contents"
	case root.Get("request.contents").IsArray():
		path = "request.contents"
	}
	history := root.Get(path)
	if !history.IsArray() {
		return nil
	}
	items := history.Array()
	first, latestUser, ends := segment(items)
	total := len(ends)
	if total <= cfg.KeepRecentTurns {
		return nil
	}
	protected := func(i int) bool {
		role := items[i].Get("role").String()
		return role == "system" || role == "developer" || i == latestUser || items[i].Get("type").String() == "compaction"
	}
	cut := foldCount(cfg, len(body), items, first, ends, protected)
	if cut == 0 {
		return nil
	}
	end := ends[cut-1]
	// Keep delayed tool results with their original calls, even across a turn boundary.
	calls := make(map[string]bool)
	folded := make([]ojson.Result, 0, end-first)
	tail := make([]ojson.Result, 0, len(items)-end)
	for i := first; i < len(items); i++ {
		item := items[i]
		if i < end && !protected(i) {
			collectCalls(item, calls)
		} else if !referencesFoldedCall(item, calls) {
			tail = append(tail, item)
			continue
		}
		folded = append(folded, item)
	}
	digest := buildDigest(folded, cut, cfg)
	merged, err := rewriteHistory(path, format, items[:first], tail, digest)
	if err != nil || ((cfg.MaxTurns == 0 || total < cfg.MaxTurns) && len(merged) >= len(history.Raw)) {
		return nil
	}
	doc := ojson.NewDoc(body)
	if err := doc.SetRaw(path, string(merged)); err != nil {
		return nil
	}
	if key := root.Get("prompt_cache_key"); cfg.RotateCacheKey && key.String() != "" {
		if err := doc.Set("prompt_cache_key", fmt.Sprintf("%s-tg%d", key.String(), cut)); err != nil {
			return nil
		}
	}
	out := doc.Bytes()
	if cfg.LogCompactions {
		log.WithFields(log.Fields{"format": format, "turns": total, "folded": cut, "bytes_before": len(body), "bytes_after": len(out)}).Info("turn guard compacted conversation")
	}
	return out
}

// Consecutive model items form one turn, including their subsequent tool results.
func segment(items []ojson.Result) (first, latestUser int, ends []int) {
	first, latestUser = -1, -1
	prevModel := false
	for i, item := range items {
		if !item.IsObject() {
			return -1, -1, nil
		}
		role, kind := item.Get("role").String(), item.Get("type").String()
		model := role == "assistant" || role == "model" ||
			kind == "reasoning" || kind == "thought" || kind == "model_output" || strings.HasSuffix(kind, "_call")
		result := !model && (role == "tool" || role == "function" ||
			strings.HasSuffix(kind, "_output") || strings.HasSuffix(kind, "_result") ||
			item.Get(`content.#(type=="tool_result")`).Exists() ||
			item.Get("parts.#(functionResponse)").Exists() || item.Get("parts.#(function_response)").Exists())
		if model {
			if first < 0 {
				first = i
			}
			if !prevModel {
				ends = append(ends, i+1)
			} else {
				ends[len(ends)-1] = i + 1
			}
		} else if result && len(ends) > 0 {
			ends[len(ends)-1] = i + 1
		} else if role == "user" || kind == "user_input" {
			latestUser = i
		}
		prevModel = model
	}
	return first, latestUser, ends
}

func foldCount(cfg config.TurnGuardConfig, bodySize int, items []ojson.Result, first int, ends []int, protected func(int) bool) int {
	total := len(ends)
	// Derive stable epochs from the full history so clients replaying it reuse the same prefix.
	cut := 0
	if cfg.MaxTurns > 0 && total >= cfg.MaxTurns {
		stride := cfg.MaxTurns - cfg.KeepRecentTurns
		cut = ((total-cfg.MaxTurns)/stride + 1) * stride
	}
	if cfg.TokenBudget > 0 {
		// Estimate one token per three UTF-8 bytes, including tools and instructions.
		remaining := (bodySize + 2) / 3
		if remaining > cfg.TokenBudget {
			target := min(cfg.TokenBudget, remaining-min(remaining, cfg.FoldStep))
			remaining += min(cfg.MaxDigestChars, bodySize)
			start := first
			for n, end := range ends[:total-cfg.KeepRecentTurns] {
				for i := start; i < end; i++ {
					if !protected(i) {
						remaining -= (len(items[i].Raw) + 2) / 3
					}
				}
				start = end
				cut = max(cut, n+1)
				if remaining <= target {
					break
				}
			}
		}
	}
	return cut
}

func collectCalls(item ojson.Result, calls map[string]bool) {
	if strings.HasSuffix(item.Get("type").String(), "_call") {
		calls[item.Get("call_id").String()] = true
		calls[item.Get("id").String()] = true
	}
	for _, c := range item.Get("tool_calls").Array() {
		calls[c.Get("id").String()] = true
	}
	for _, c := range item.Get("content").Array() {
		if c.Get("type").String() == "tool_use" {
			calls[c.Get("id").String()] = true
		}
	}
	for _, p := range item.Get("parts").Array() {
		calls[p.Get("functionCall.id").String()] = true
		calls[p.Get("function_call.id").String()] = true
	}
	delete(calls, "")
}

func referencesFoldedCall(item ojson.Result, calls map[string]bool) bool {
	if len(calls) == 0 {
		return false
	}
	kind := item.Get("type").String()
	if calls[item.Get("tool_call_id").String()] || ((strings.HasSuffix(kind, "_result") || strings.HasSuffix(kind, "_output")) && calls[item.Get("call_id").String()]) {
		return true
	}
	for _, c := range item.Get("content").Array() {
		if calls[c.Get("tool_use_id").String()] {
			return true
		}
	}
	for _, p := range item.Get("parts").Array() {
		if calls[p.Get("functionResponse.id").String()] || calls[p.Get("function_response.id").String()] {
			return true
		}
	}
	return false
}

func rewriteHistory(path string, format translator.Format, prefix, tail []ojson.Result, digest string) ([]byte, error) {
	text, _ := json.Marshal(digest)
	checkpoint := `{"role":"user","content":` + string(text) + `}`
	mergeUsers := format == translator.FormatClaude
	field := "content"
	switch path {
	case "contents", "request.contents":
		field = "parts"
		mergeUsers = true
		checkpoint = `{"role":"user","parts":[{"text":` + string(text) + `}]}`
	case "input":
		if format == translator.FormatInteractions {
			checkpoint = `{"type":"user_input","content":[{"type":"text","text":` + string(text) + `}]}`
		} else {
			checkpoint = `{"type":"message","role":"user","content":[{"type":"input_text","text":` + string(text) + `}]}`
		}
	}
	all := make([]ojson.Result, 0, len(prefix)+1+len(tail))
	all = append(all, prefix...)
	all = append(all, ojson.Parse(checkpoint))
	all = append(all, tail...)
	var out []string
	for i := 0; i < len(all); i++ {
		item := all[i]
		if !mergeUsers || item.Get("role").String() != "user" || i+1 == len(all) || all[i+1].Get("role").String() != "user" {
			out = append(out, item.Raw)
			continue
		}
		// Preserve non-text parts and cache controls when merging adjacent user messages.
		var parts []string
		for ; i < len(all) && all[i].Get("role").String() == "user"; i++ {
			v := all[i].Get(field)
			if v.Type == ojson.String {
				parts = append(parts, `{"type":"text","text":`+v.Raw+`}`)
			} else if v.IsArray() {
				for _, p := range v.Array() {
					parts = append(parts, p.Raw)
				}
			} else {
				return nil, fmt.Errorf("unsupported user content")
			}
		}
		i--
		itemDoc := ojson.NewDocString(item.Raw)
		if err := itemDoc.SetRaw(field, "["+strings.Join(parts, ",")+"]"); err != nil {
			return nil, err
		}
		out = append(out, itemDoc.String())
	}
	size := 2 + len(out)
	for _, v := range out {
		size += len(v)
	}
	result := make([]byte, 1, size)
	result[0] = '['
	for i, v := range out {
		if i > 0 {
			result = append(result, ',')
		}
		result = append(result, v...)
	}
	return append(result, ']'), nil
}
