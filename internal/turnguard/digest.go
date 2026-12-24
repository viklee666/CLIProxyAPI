package turnguard

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func clip(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	last := 0
	for i := range s {
		if limit == 0 {
			return s[:last] + "…"
		}
		last = i
		limit--
	}
	return s
}

func excerpt(s string, limit int) string {
	for _, tag := range []string{"environment_context", "system-reminder", "codex_apps_client_time_context"} {
		var clean strings.Builder
		for {
			left, rest, ok := strings.Cut(s, "<"+tag+">")
			if !ok {
				break
			}
			_, right, ok := strings.Cut(rest, "</"+tag+">")
			if !ok {
				break
			}
			clean.WriteString(left)
			s = right
		}
		if clean.Len() > 0 {
			clean.WriteString(s)
			s = clean.String()
		}
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "data:") {
		return "[attachment]"
	}
	return strings.Join(strings.Fields(clip(s, limit)), " ")
}

// Extract visible text and selected tool details, skipping private reasoning,
// image data and protocol-specific signatures.
func buildDigest(items []ojson.Result, cut int, cfg config.TurnGuardConfig) string {
	tag := "turn-guard-checkpoint"
	if cfg.Mode == "handoff" {
		tag = "turn-guard-session-handoff"
	}
	head := fmt.Sprintf("<%s folded_turns=\"1..%d\">\nEarlier conversation excerpts:\n", tag, cut)
	foot := "\n</" + tag + ">"
	budget := cfg.MaxDigestChars - len(head) - len(foot)
	// Reserve room for user corrections and the latest plan in handoff mode.
	var priority, history []string
	add := func(label, text string) {
		if text == "" {
			return
		}
		if text = excerpt(text, min(900, budget)); text == "" {
			return
		}
		line := label + ": " + text
		if cfg.Mode == "handoff" {
			switch label {
			case "Goal", "Plan", "File", "user", "user_input", "agent_message":
				priority = append(priority, line)
				return
			}
		}
		history = append(history, line)
	}
	tool := func(name string, args ojson.Result) {
		if name == "" {
			return
		}
		if args.Type == ojson.String && strings.HasPrefix(args.String(), "{") {
			args = ojson.Parse(args.String())
		}
		switch name {
		case "apply_patch":
			patch := args.String()
			if args.IsObject() {
				patch = args.Get("input").String()
			}
			for line := range strings.SplitSeq(patch, "\n") {
				if strings.HasPrefix(line, "*** ") && strings.Contains(line, ": ") {
					add("File", line[4:])
				}
			}
		case "update_plan":
			add("Plan", args.Get("plan").Raw)
		case "update_goal", "create_goal":
			if goal := args.Get("objective").String(); goal != "" {
				add("Goal", goal)
			} else {
				add("Goal", args.Get("status").String())
			}
		case "exec_command":
			add("Command", args.Get("cmd").String())
		default:
			add("Tool", name)
		}
	}
	for _, item := range items {
		role, kind := item.Get("role").String(), item.Get("type").String()
		if role == "" {
			role = kind
		}
		if kind == "thought" || kind == "reasoning" {
			continue
		}
		if strings.HasSuffix(kind, "_call") {
			args := item.Get("arguments")
			if !args.Exists() {
				args = item.Get("input")
			}
			tool(item.Get("name").String(), args)
		}
		for _, call := range item.Get("tool_calls").Array() {
			tool(call.Get("function.name").String(), call.Get("function.arguments"))
		}
		for _, key := range []string{"content", "parts", "output", "result"} {
			value := item.Get(key)
			if value.Type == ojson.String {
				add(role, value.String())
				continue
			}
			for _, part := range value.Array() {
				if part.Get("thought").Bool() {
					continue
				}
				switch part.Get("type").String() {
				case "thinking", "redacted_thinking":
					continue
				case "image", "image_url", "input_image":
					add(role, "[image]")
				case "tool_use":
					tool(part.Get("name").String(), part.Get("input"))
				case "tool_result":
					add("Result", part.Get("content").String())
				default:
					add(role, part.Get("text").String())
					tool(part.Get("functionCall.name").String(), part.Get("functionCall.args"))
					add("Result", part.Get("functionResponse.response.output").String())
				}
			}
		}
	}
	if len(priority) == 0 {
		return head + recentLines(history, budget) + foot
	}
	important := recentLines(priority, budget)
	rest := recentLines(history, budget-utf8.RuneCountInString(important)-1)
	if rest != "" {
		important += "\n" + rest
	}
	return head + important + foot
}

// Keep the latest evidence first when a section exceeds its character budget.
func recentLines(lines []string, budget int) string {
	start := len(lines)
	for start > 0 && budget > 0 {
		start--
		if chars := utf8.RuneCountInString(lines[start]); chars > budget {
			lines[start] = clip(lines[start], budget)
			break
		} else {
			budget -= chars + 1
		}
	}
	return strings.Join(lines[start:], "\n")
}
