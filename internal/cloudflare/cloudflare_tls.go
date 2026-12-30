package cloudflare

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type cloudflareTLSInput struct {
	ZoneID       string   `json:"zoneId"`
	CertID       string   `json:"certId"`
	Cursor       string   `json:"cursor"`
	Mode         string   `json:"mode"`
	Enabled      *bool    `json:"enabled"`
	CSR          string   `json:"csr"`
	Hostnames    []string `json:"hostnames"`
	ValidityDays int      `json:"validityDays"`
}

type cloudflareSetting struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

type cloudflareOriginCertificate struct {
	ID          string   `json:"id"`
	Certificate string   `json:"certificate,omitempty"`
	Hostnames   []string `json:"hostnames,omitempty"`
	ExpiresOn   string   `json:"expires_on,omitempty"`
}

func (c cloudflare) tls(ctx context.Context, tool string, args json.RawMessage) (json.RawMessage, error) {
	var in cloudflareTLSInput
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	if tool == "revoke_origin_certificate" || tool == "preview_revoke_origin_certificate" {
		if !validPathID(in.CertID) {
			return nil, ErrInput
		}
		var cert cloudflareOriginCertificate
		path := "/certificates/" + url.PathEscape(in.CertID)
		if tool == "preview_revoke_origin_certificate" {
			if _, err := c.json(ctx, http.MethodGet, path, nil, &cert); err != nil {
				return nil, err
			}
			if cert.ID != in.CertID {
				return nil, errBadReply
			}
			names := strings.Join(cert.Hostnames, ", ")
			return json.Marshal(OpsPreview{
				Summary: LocalText{ZH: "吊销源站证书", EN: "Revoke origin certificate"},
				Lines:   []LocalText{{ZH: names, EN: names}},
				Deletes: []OpsPreviewItem{{ID: cert.ID, Kind: "certificate", Name: cert.ID}},
			})
		}
		_, err := c.json(ctx, http.MethodDelete, path, nil, &cert)
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			ID string `json:"id"`
		}{cert.ID})
	}
	if !validPathID(in.ZoneID) {
		return nil, ErrInput
	}
	zonePath := "/zones/" + url.PathEscape(in.ZoneID)
	switch tool {
	case "get_zone_settings":
		values := make(map[string]any)
		for _, name := range []string{"ssl", "always_use_https", "tls_client_auth"} {
			setting, err := c.setting(ctx, zonePath, name, "")
			if err != nil {
				return nil, err
			}
			values[name] = setting.Value
		}
		var packs []struct {
			ID     string `json:"id"`
			Type   string `json:"type"`
			Status string `json:"status"`
		}
		if _, err := c.json(ctx, http.MethodGet, zonePath+"/ssl/certificate_packs?status=all", nil, &packs); err != nil {
			return nil, err
		}
		values["edgeCertificates"] = packs
		return json.Marshal(values)
	case "set_ssl_mode":
		if in.Mode != "full" && in.Mode != "strict" {
			return nil, ErrInput
		}
		return c.setAndReadBack(ctx, zonePath, "ssl", in.Mode)
	case "set_always_use_https", "set_origin_pull":
		if in.Enabled == nil {
			return nil, ErrInput
		}
		name := "always_use_https"
		if tool == "set_origin_pull" {
			name = "tls_client_auth"
		}
		value := "off"
		if *in.Enabled {
			value = "on"
		}
		return c.setAndReadBack(ctx, zonePath, name, value)
	case "issue_origin_certificate":
		return c.issueOriginCertificate(ctx, in)
	case "list_origin_certificates":
		page, err := nextPage(in.Cursor)
		if err != nil {
			return nil, err
		}
		var certs []struct {
			cloudflareOriginCertificate
			Created json.RawMessage `json:"created,omitempty"`
		}
		result, err := c.json(ctx, http.MethodGet, "/certificates?zone_id="+url.QueryEscape(in.ZoneID)+"&per_page=50&page="+strconv.Itoa(page), nil, &certs)
		if err != nil {
			return nil, err
		}
		next := ""
		if page < result.Info.Pages {
			next = strconv.Itoa(page + 1)
		}
		return json.Marshal(map[string]any{"rows": certs, "next": next, "total": result.Info.Total})
	}
	return nil, ErrUnknownTool
}

func (c cloudflare) setting(ctx context.Context, zonePath, name, value string) (cloudflareSetting, error) {
	var setting cloudflareSetting
	method := http.MethodGet
	var body []byte
	if value != "" {
		method = http.MethodPatch
		body, _ = json.Marshal(map[string]string{"value": value})
	}
	_, err := c.json(ctx, method, zonePath+"/settings/"+name, body, &setting)
	if err == nil && (setting.ID != name || setting.Value == "") {
		err = errBadReply
	}
	return setting, err
}

func (c cloudflare) setAndReadBack(ctx context.Context, zonePath, name, value string) (json.RawMessage, error) {
	if _, err := c.setting(ctx, zonePath, name, value); err != nil {
		return nil, err
	}
	setting, err := c.setting(ctx, zonePath, name, "")
	if err != nil {
		return nil, err
	}
	if setting.Value != value {
		return nil, &UpstreamError{Status: http.StatusConflict, VendorCode: "ops_readback_mismatch"}
	}
	return json.Marshal(setting)
}

func (c cloudflare) issueOriginCertificate(ctx context.Context, in cloudflareTLSInput) (json.RawMessage, error) {
	block, rest := pem.Decode([]byte(strings.TrimSpace(in.CSR)))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(strings.TrimSpace(string(rest))) != 0 ||
		!strings.HasPrefix(strings.TrimSpace(in.CSR), "-----BEGIN CERTIFICATE REQUEST-----") ||
		!slices.Contains([]int{7, 30, 90, 365, 730, 1095, 5475}, in.ValidityDays) || len(in.Hostnames) == 0 || len(in.Hostnames) > 200 {
		return nil, ErrInput
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil {
		return nil, ErrInput
	}
	requestType := ""
	switch csr.PublicKey.(type) {
	case *ecdsa.PublicKey:
		requestType = "origin-ecc"
	case *rsa.PublicKey:
		requestType = "origin-rsa"
	default:
		return nil, ErrInput
	}
	if len(csr.DNSNames) != len(in.Hostnames) || len(csr.IPAddresses)+len(csr.EmailAddresses)+len(csr.URIs) != 0 {
		return nil, ErrInput
	}
	var zone cloudflareZone
	if _, err := c.json(ctx, http.MethodGet, "/zones/"+url.PathEscape(in.ZoneID), nil, &zone); err != nil {
		return nil, err
	}
	if zone.ID != in.ZoneID || zone.Name == "" {
		return nil, errBadReply
	}
	domain := strings.ToLower(zone.Name)
	requestNames := make([]string, len(in.Hostnames))
	for i, name := range in.Hostnames {
		name = strings.ToLower(name)
		if name != domain && !strings.HasSuffix(name, "."+domain) {
			return nil, ErrInput
		}
		requestNames[i] = name
	}
	csrNames := make([]string, len(csr.DNSNames))
	for i, name := range csr.DNSNames {
		csrNames[i] = strings.ToLower(name)
	}
	slices.Sort(requestNames)
	slices.Sort(csrNames)
	if !slices.Equal(requestNames, csrNames) {
		return nil, ErrInput
	}
	body, _ := json.Marshal(map[string]any{"csr": in.CSR, "hostnames": requestNames, "request_type": requestType, "requested_validity": in.ValidityDays})
	var cert cloudflareOriginCertificate
	if _, err := c.json(ctx, http.MethodPost, "/certificates", body, &cert); err != nil {
		return nil, err
	}
	if !validPathID(cert.ID) || cert.Certificate == "" {
		// The POST succeeded, so a certificate may exist.
		return nil, errUncertainOutcome
	}
	return json.Marshal(struct {
		cloudflareOriginCertificate
		Created []OpsCreated `json:"created"`
	}{cert, []OpsCreated{{Kind: "certificate", ID: cert.ID}}})
}
