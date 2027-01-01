package helps

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/MoeForge/moego/regexp"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// ErrRetryCodexHistory never leaves the executor. Unwind the first attempt (including
// its connection and session locks) before rebuilding from the original request.
var ErrRetryCodexHistory = errors.New("retry Codex without rejected encrypted history")

type codexHistoryRetryKey struct{}

func RunCodexHistoryRetry[T any](ctx context.Context, attempt func(context.Context) (T, error)) (T, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	result, err := attempt(ctx)
	if err != ErrRetryCodexHistory || ctx.Value(codexHistoryRetryKey{}) != nil {
		return result, err
	}
	if errCtx := ctx.Err(); errCtx != nil {
		return result, errCtx
	}
	LogWithRequestID(ctx).Info("codex: retrying rejected encrypted history once on the same credential")
	return attempt(context.WithValue(ctx, codexHistoryRetryKey{}, true))
}

func IsCodexHistoryRetry(ctx context.Context) bool {
	return ctx != nil && ctx.Value(codexHistoryRetryKey{}) != nil
}

// CanRecoverCodexHistory checks the final outbound input. Never replay a delta,
// a reference-only continuation, or a request with no readable user history.
func CanRecoverCodexHistory(ctx context.Context, original []byte, doc *ojson.Doc) bool {
	if ctx.Value(codexHistoryRetryKey{}) != nil || cliproxyexecutor.RequestScopedRetriesDisabled(ctx) || cliproxyexecutor.RequiredUpstreamWebsocket(ctx) ||
		ojson.GetBytesNoCopy(original, "previous_response_id").String() != "" || doc.Get("previous_response_id").String() != "" {
		return false
	}
	var encrypted, user bool
	for _, item := range doc.Get("input").Array() {
		switch item.Get("type").String() {
		case "item_reference":
			return false
		case "reasoning":
			content := item.Get("encrypted_content")
			encrypted = encrypted || content.Type == ojson.String && content.String() != ""
		case "message", "":
			if item.Get("role").String() == "user" {
				content := item.Get("content")
				user = user || content.Type == ojson.String && strings.TrimSpace(content.String()) != "" || content.IsArray() && content.Get("#").Int() > 0
			}
		}
	}
	return encrypted && user
}

var codexRelayRejection = regexp.MustCompile(`^Invalid request\. Please check your input parameters\. \[trace_id=[A-Za-z0-9_-]+ code=30000\]$`)

func CodexHistoryRejected(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	rejection := ojson.GetBytesNoCopy(body, "error")
	message := strings.TrimSpace(rejection.Get("message").String())
	switch rejection.Get("code").String() {
	case "invalid_encrypted_content", "thinking_signature_invalid":
		return !strings.Contains(message, "item cmp_")
	case "invalid_request_unclassified":
		return rejection.Get("type").String() == "invalid_request_error" && rejection.Get("param").String() == "" && codexRelayRejection.MatchString(message)
	case "", "invalid_request_error", "bad_request":
		return strings.Contains(message, "created under a different Azure OpenAI resource") ||
			strings.HasPrefix(message, "The encrypted content for item rs_") && strings.Contains(message, "could not be verified")
	}
	return false
}

// RecoverCodexHistoryDoc runs after replay injection and before payload rules.
// Resource-local IDs can be stale even when they have the expected prefix.
// Keep tool call_id links, tool outputs, compaction and generation settings intact.
func RecoverCodexHistoryDoc(ctx context.Context, doc *ojson.Doc) error {
	if !IsCodexHistoryRetry(ctx) {
		return nil
	}
	items := doc.Get("input").Array()
	kept := make([]string, 0, len(items))
	for _, item := range items {
		raw := item.Raw
		switch item.Get("type").String() {
		case "reasoning":
			continue
		case "message", "", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output":
			if item.Get("id").Exists() {
				entry := ojson.NewDocString(raw)
				if errDelete := entry.Delete("id"); errDelete != nil {
					return errDelete
				}
				raw = entry.String()
			}
		}
		kept = append(kept, raw)
	}
	return doc.SetRawBytes("input", JoinRawJSONStrings(kept))
}
