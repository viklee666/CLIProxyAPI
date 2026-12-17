// Package decisions exposes native non-streaming decision APIs.
package decisions

import (
	"net/http"

	"github.com/gin-gonic/gin"
	decisionprotocol "github.com/router-for-me/CLIProxyAPI/v7/internal/decisions"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers"
)

type APIHandler struct {
	*handlers.BaseAPIHandler
	protocol string
}

func NewAPIHandler(base *handlers.BaseAPIHandler, protocol string) *APIHandler {
	return &APIHandler{BaseAPIHandler: base, protocol: protocol}
}

func (h *APIHandler) HandlerType() string { return decisionprotocol.Format(h.protocol) }

// Models are published through the shared /v1/models catalog.
func (h *APIHandler) Models() []map[string]any { return nil }

func (h *APIHandler) Decisions(c *gin.Context) {
	body, errRead := c.GetRawData()
	if errRead != nil {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{Error: handlers.ErrorDetail{Message: "unable to read decisions request body", Type: "invalid_request_error"}})
		return
	}
	model, errValidate := decisionprotocol.ValidateRequest(body, h.protocol)
	if errValidate != nil {
		c.JSON(http.StatusBadRequest, handlers.ErrorResponse{Error: handlers.ErrorDetail{Message: errValidate.Error(), Type: "invalid_request_error"}})
		return
	}
	ctx, cancel := h.GetContextWithCancel(h, c, c.Request.Context())
	defer cancel(nil)
	c.Header("Content-Type", "application/json")
	stopKeepAlive := h.StartNonStreamingKeepAlive(c, ctx)
	resp, errMsg := h.ExecuteProtocolWithAuthManager(ctx, handlers.ProtocolExecutionRequest{
		EntryProtocol: h.HandlerType(), ExitProtocol: h.HandlerType(),
		ForcedProvider: decisionprotocol.Provider(h.protocol), Model: model,
		Body: body, Headers: c.Request.Header, Query: c.Request.URL.Query(),
	})
	stopKeepAlive()
	if errMsg != nil {
		h.WriteErrorResponse(c, errMsg)
		cancel(errMsg.Error)
		return
	}
	handlers.WriteUpstreamHeaders(c.Writer.Header(), resp.Headers)
	c.Data(http.StatusOK, "application/json", resp.Body)
}
