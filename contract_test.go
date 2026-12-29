package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lumenlanai/kite-plugin-cloudflare/internal/cloudflare"
	"github.com/lumenlanai/kite/pluginsdk/contract"
	"github.com/lumenlanai/kite/pluginsdk/manifest"
	"github.com/lumenlanai/kite/pluginsdk/server"
)

func TestContract(t *testing.T) {
	meta := map[string]json.RawMessage{
		server.MetaCallID: json.RawMessage(`"contract"`),
		server.MetaLocale: json.RawMessage(`"en"`),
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
		// The service still answers 200 for a token that has expired.
		Upstream: upstreamFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader(`{"success":true,"result":{"status":"expired"}}`))}, nil
		}),
		Calls: []contract.Call{
			{
				Server: "cloudflare", Tool: "get_account", Meta: meta,
				Check: func(t *testing.T, result json.RawMessage, err error) {
					if err != nil || !strings.Contains(string(result), `"code":"credential_rejected"`) {
						t.Fatalf("expired token returned %s (%v)", result, err)
					}
				},
			},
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
	if m.Protocol != "1.3" {
		t.Fatalf("plugin protocol = %q, want 1.3", m.Protocol)
	}
	if want := (manifest.LocalText{ZH: "网站、DNS 与用量费用", EN: "Sites, DNS and usage costs"}); m.Extension.Description != want {
		t.Fatalf("plugin description = %+v, want %+v", m.Extension.Description, want)
	}
	for tool, kind := range map[string]string{"create_dns_record": "dns_record", "issue_origin_certificate": "certificate"} {
		if creates := m.Tools[tool].Creates; !slices.Equal(creates, []string{kind}) {
			t.Fatalf("%s creates %v, want [%s]", tool, creates, kind)
		}
	}
	plugin, err := cloudflare.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := plugin.Handle(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
	var initialized struct {
		Result struct {
			ServerInfo struct {
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &initialized); err != nil || initialized.Result.ServerInfo.Version != m.Version {
		t.Fatalf("server version differs from manifest %s: %s (%v)", m.Version, raw, err)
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

// The fake service stands behind the host: it receives the account token and
// echoes it, and nothing the plugin returns carries it.
func TestContractProxy(t *testing.T) {
	const token = "contract-fixture-token"
	var sent []string
	contract.Run(t, contract.Options{
		Root: ".",
		Upstream: upstreamFunc(func(req *http.Request) (*http.Response, error) {
			sent = append(sent, req.Method+" "+req.URL.String()+" "+req.Header.Get("Authorization"))
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader(strings.ReplaceAll(`{"success":true,"result":{"id":"record-fixture","content":"TOKEN"}}`, "TOKEN", token)))}, nil
		}),
		Calls: []contract.Call{{
			Server: "cloudflare", Tool: "get_dns_record", Arguments: json.RawMessage(`{"zoneId":"zone-fixture","recordId":"record-fixture"}`),
			Check: func(t *testing.T, result json.RawMessage, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(result), token) || !strings.Contains(string(result), `"content":"**********************"`) {
					t.Fatalf("plugin returned %s", result)
				}
			},
		}},
	})
	want := "GET https://api.cloudflare.com/client/v4/zones/zone-fixture/dns_records/record-fixture Bearer contract-fixture-token"
	if len(sent) != 1 || sent[0] != want {
		t.Fatalf("service received %q, want %q", sent, want)
	}
}

type upstreamFunc func(*http.Request) (*http.Response, error)

func (f upstreamFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
