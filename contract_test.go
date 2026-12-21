package main

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/lumenlanai/kite/pluginsdk/contract"
	"github.com/lumenlanai/kite/pluginsdk/manifest"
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

func TestResourceActionManifest(t *testing.T) {
	pluginJSON, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	mcpJSON, err := os.ReadFile("mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Parse(pluginJSON, mcpJSON)
	if err != nil {
		t.Fatal(err)
	}
	if m.Protocol != "1.1" {
		t.Fatalf("plugin protocol = %q, want 1.1", m.Protocol)
	}
	want := map[string]*manifest.ResourceAction{
		"delete_dns_record": {Action: "delete", Kinds: []string{"dns_record"}, Arguments: map[string]json.RawMessage{
			"id": json.RawMessage(`"$id"`),
		}},
	}
	got := make(map[string]*manifest.ResourceAction)
	for name, tool := range m.Tools {
		if tool.ResourceAction != nil {
			got[name] = tool.ResourceAction
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected resource actions: %+v", got)
	}

	const badTool = "delete_dns_record"
	tool := m.Tools[badTool]
	tool.Risk = "write"
	m.Tools[badTool] = tool
	var invalid *manifest.InputError
	if err := m.Validate(); !errors.As(err, &invalid) || invalid.Field != "tools."+badTool+".resourceAction" {
		t.Fatalf("invalid action risk returned %v", err)
	}
}
