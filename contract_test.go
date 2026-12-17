package main

import (
	"encoding/json"
	"testing"

	"github.com/lumenlanai/kite/pluginsdk/contract"
	"github.com/lumenlanai/kite/pluginsdk/server"
)

func TestContract(t *testing.T) {
	meta := map[string]json.RawMessage{
		server.MetaCredentials: json.RawMessage(`{"token":"contract-placeholder"}`),
		server.MetaCallID:      json.RawMessage(`"contract"`),
		server.MetaLocale:      json.RawMessage(`"en"`),
	}
	checkInputError := func(t *testing.T, result json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Code string `json:"code"`
			} `json:"structuredContent"`
		}
		if err := json.Unmarshal(result, &reply); err != nil || !reply.IsError ||
			reply.StructuredContent.Code != "mcp_input_invalid" {
			t.Fatalf("invalid input returned %s (%v)", result, err)
		}
	}
	contract.Run(t, contract.Options{
		Root: ".",
		Calls: []contract.Call{
			{
				Server: "cloudflare", Tool: "get_dns_record",
				Arguments: json.RawMessage(`{"zoneId":"zone-fixture"}`),
				Meta:      meta, Check: checkInputError,
			},
			{
				Server: "cloudflare", Tool: "preview_delete_dns_record",
				Arguments: json.RawMessage(`{"zoneId":"zone-fixture"}`),
				Meta:      meta, Check: checkInputError,
			},
		},
	})
}
