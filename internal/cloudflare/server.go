package cloudflare

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/lumenlanai/kite/pluginsdk/server"
)

//go:embed tools.json
var toolDefinitions []byte

func New(do Requester) (*server.Server, error) {
	if do == nil {
		do = send
	}
	connector := cloudflare{transport{do: do, host: "api.cloudflare.com"}}
	var definitions []struct {
		Name        string          `json:"name"`
		Label       LocalText       `json:"label"`
		Description LocalText       `json:"description"`
		InputSchema json.RawMessage `json:"inputSchema"`
	}
	if err := json.Unmarshal(toolDefinitions, &definitions); err != nil {
		return nil, err
	}
	tools := make([]server.Tool, 0, len(definitions))
	for _, definition := range definitions {
		description := definition.Description.EN
		if description == "" {
			description = definition.Label.EN
		}
		tools = append(tools, server.Tool{
			Name: definition.Name, Description: description, InputSchema: definition.InputSchema,
			Call: func(ctx context.Context, call server.Call) (server.Result, error) {
				var callID string
				_ = json.Unmarshal(call.Meta[server.MetaCallID], &callID)
				result, err := connector.Call(ctx, call.Name, call.Arguments, callID)
				if err != nil {
					_, hasFrozenPreview := call.Meta[server.MetaPreview]
					return server.Result{}, toolFailure(err, hasFrozenPreview)
				}
				content, err := json.Marshal(map[string]string{"type": "text", "text": string(result)})
				if err != nil {
					return server.Result{}, err
				}
				return server.Result{Content: []json.RawMessage{content}, StructuredContent: result}, nil
			},
		})
	}
	return server.New("cloudflare", "1.2.0", tools)
}

type toolError string

func (e toolError) Error() string { return string(e) }
func (e toolError) Code() string  { return string(e) }

func toolFailure(err error, hasFrozenPreview bool) error {
	var upstream *UpstreamError
	switch {
	case errors.Is(err, ErrInput):
		return toolError("mcp_input_invalid")
	case errors.Is(err, errDNSRecordNotFound):
		if hasFrozenPreview {
			return toolError("ops_preview_stale")
		}
		return toolError("not_found")
	case errors.As(err, &upstream):
		switch upstream.VendorCode {
		case "ops_readback_mismatch", "credential_rejected":
			return toolError(upstream.VendorCode)
		case "AccessDenied", "InvalidAccessKey", "SignatureDoesNotMatch", "OperationDenied.AccountWeakVerified":
			return toolError("ops_permission_denied")
		}
		if upstream.Status == http.StatusUnauthorized || upstream.Status == http.StatusForbidden {
			return toolError("ops_permission_denied")
		}
		if upstream.Status >= 500 {
			return toolError("ops_outcome_unknown")
		}
	case errors.Is(err, errUncertainOutcome), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return toolError("ops_outcome_unknown")
	}
	return toolError("ops_upstream_rejected")
}
