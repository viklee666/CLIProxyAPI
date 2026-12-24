package executor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/decisions"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
	log "github.com/sirupsen/logrus"
)

// DecisionsExecutor forwards one native non-streaming decision protocol. Each
// protocol has its own provider binding, preventing cross-protocol failover.
type DecisionsExecutor struct {
	cfg      *config.Config
	protocol string
}

func NewDecisionsExecutor(cfg *config.Config, protocol string) *DecisionsExecutor {
	return &DecisionsExecutor{cfg: cfg, protocol: protocol}
}

func (e *DecisionsExecutor) Identifier() string { return decisions.Provider(e.protocol) }

func (e *DecisionsExecutor) RequestToFormat(_ cliproxyexecutor.Request, _ cliproxyexecutor.Options) sdktranslator.Format {
	return sdktranslator.FromString(decisions.Format(e.protocol))
}

func (e *DecisionsExecutor) PrepareRequest(req *http.Request, auth *cliproxyauth.Auth) error {
	if req == nil || auth == nil {
		return fmt.Errorf("decisions request and credential are required")
	}
	key := strings.TrimSpace(auth.Attributes["api_key"])
	if key == "" {
		return fmt.Errorf("decisions API key is missing")
	}
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Del("Authorization")
	req.Header.Del("x-goog-api-key")
	if e.protocol == decisions.Gemini && auth.Attributes["decisions_auth_type"] != "bearer" {
		req.Header.Set("x-goog-api-key", key)
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	util.ApplyCustomHeadersFromAttrs(req, auth.Attributes)
	return nil
}

func (e *DecisionsExecutor) HttpRequest(ctx context.Context, auth *cliproxyauth.Auth, req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, fmt.Errorf("decisions request is required")
	}
	if ctx == nil {
		ctx = req.Context()
	}
	req = req.WithContext(ctx)
	if errPrepare := e.PrepareRequest(req, auth); errPrepare != nil {
		return nil, errPrepare
	}
	return helps.NewProxyAwareHTTPClient(ctx, e.cfg, auth, 0).Do(req)
}

func (e *DecisionsExecutor) Execute(ctx context.Context, auth *cliproxyauth.Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (resp cliproxyexecutor.Response, err error) {
	format := sdktranslator.FromString(decisions.Format(e.protocol))
	if e.protocol == decisions.OpenAI && opts.SourceFormat == sdktranslator.FormatOpenAIDecisions {
		format = sdktranslator.FormatOpenAIDecisions
	}
	if opts.Stream || opts.SourceFormat != format || cliproxyexecutor.ResponseFormatOrSource(opts) != format {
		return resp, statusErr{code: http.StatusBadRequest, msg: "this Decisions provider requires its native non-streaming protocol"}
	}
	if auth == nil {
		return resp, statusErr{code: http.StatusUnauthorized, msg: "decisions credential is missing"}
	}
	if _, errValidate := decisions.ValidateRequest(req.Payload, e.protocol); errValidate != nil {
		return resp, statusErr{code: http.StatusBadRequest, msg: errValidate.Error()}
	}
	endpoint, errEndpoint := decisions.Endpoint(auth.Attributes["base_url"], e.protocol)
	if errEndpoint != nil {
		return resp, statusErr{code: http.StatusBadRequest, msg: errEndpoint.Error()}
	}
	doc := ojson.NewDoc(req.Payload)
	if errSet := doc.Set("model", req.Model); errSet != nil {
		return resp, fmt.Errorf("set decisions upstream model: %w", errSet)
	}
	payload := doc.Bytes()
	payload = helps.ApplyPayloadConfigWithRequest(e.cfg, req.Model, format.String(), format.String(), "", payload, opts.OriginalRequest, helps.PayloadRequestedModel(opts, req.Model), helps.PayloadRequestPath(opts), opts.Headers)
	// System One has no stream field, including when its value would be false.
	if e.protocol == decisions.TypeSafe {
		doc := ojson.NewDoc(payload)
		if err = doc.Delete("stream"); err != nil {
			return resp, fmt.Errorf("prepare System One request: %w", err)
		}
		payload = doc.Bytes()
	}
	if _, errValidate := decisions.ValidateRequest(payload, e.protocol); errValidate != nil {
		return resp, statusErr{code: http.StatusBadRequest, msg: errValidate.Error()}
	}
	reporter := helps.NewExecutorUsageReporter(ctx, e, req.Model, auth)
	defer reporter.TrackFailure(ctx, &err)
	httpReq, errRequest := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if errRequest != nil {
		return resp, fmt.Errorf("create decisions request: %w", errRequest)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if errPrepare := e.PrepareRequest(httpReq, auth); errPrepare != nil {
		return resp, errPrepare
	}
	util.ApplyCustomHeadersFromAttrs(httpReq, auth.Attributes, opts.Headers)
	authType, authValue := auth.AccountInfo()
	helps.RecordAPIRequest(ctx, e.cfg, helps.UpstreamRequestLog{URL: endpoint, Method: http.MethodPost, Headers: httpReq.Header.Clone(), Body: payload, Provider: e.Identifier(), AuthID: auth.ID, AuthLabel: auth.Label, AuthType: authType, AuthValue: authValue})
	client := reporter.TrackHTTPClient(helps.NewProxyAwareHTTPClient(ctx, e.cfg, auth, 0))
	httpResp, errDo := client.Do(httpReq)
	if errDo != nil {
		helps.RecordAPIResponseError(ctx, e.cfg, errDo)
		return resp, errDo
	}
	defer func() {
		if errClose := httpResp.Body.Close(); errClose != nil {
			log.WithError(errClose).Error("close decisions response body")
		}
	}()
	helps.RecordAPIResponseMetadata(ctx, e.cfg, httpResp.StatusCode, httpResp.Header.Clone())
	body, errRead := io.ReadAll(httpResp.Body)
	if errRead != nil {
		helps.RecordAPIResponseError(ctx, e.cfg, errRead)
		return resp, errRead
	}
	helps.AppendAPIResponseChunk(ctx, e.cfg, body)
	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		return resp, newOpenAICompatStatusError(httpResp.StatusCode, httpResp.Header, body)
	}
	validJSON := ojson.ValidBytes(body) && ojson.ParseBytes(body).IsObject()
	blockedGemini := e.protocol == decisions.Gemini && (ojson.GetBytes(body, "prompt_feedback").Exists() || ojson.GetBytes(body, "promptFeedback").Exists())
	if !validJSON || (!ojson.GetBytes(body, "answers").Exists() && !blockedGemini) {
		return resp, statusErr{code: http.StatusBadGateway, msg: "decisions upstream returned an invalid JSON response or omitted answers"}
	}
	detail := helps.ParseOpenAIUsage(body)
	if e.protocol == decisions.Gemini {
		detail = helps.ParseInteractionsUsage(body)
	}
	reporter.ObserveResponseModel(body)
	reporter.Publish(ctx, detail)
	reporter.EnsurePublished(ctx)
	return cliproxyexecutor.Response{Payload: body, Headers: httpResp.Header.Clone()}, nil
}

func (e *DecisionsExecutor) ExecuteStream(context.Context, *cliproxyauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	return nil, statusErr{code: http.StatusBadRequest, msg: "Decisions does not support streaming"}
}

func (e *DecisionsExecutor) CountTokens(context.Context, *cliproxyauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, statusErr{code: http.StatusNotImplemented, msg: "Decisions does not provide a token-counting endpoint"}
}

func (e *DecisionsExecutor) Refresh(_ context.Context, auth *cliproxyauth.Auth) (*cliproxyauth.Auth, error) {
	return auth, nil
}
