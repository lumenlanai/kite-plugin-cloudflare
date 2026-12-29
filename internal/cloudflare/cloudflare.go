package cloudflare

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type cloudflare struct{ transport }

const pageSize = 50

type cloudflareZone struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Account struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"account"`
}

type cloudflareResponse struct {
	httpStatus int
	Success    bool            `json:"success"`
	Result     json.RawMessage `json:"result"`
	Info       struct {
		Total int `json:"total_count"`
		Pages int `json:"total_pages"`
	} `json:"result_info"`
	Errors []struct {
		Code    json.Number `json:"code"`
		Message string      `json:"message"`
	} `json:"errors"`
}

type cloudflareDNS struct {
	Name    string `json:"name,omitempty"`
	Type    string `json:"type,omitempty"`
	Content string `json:"content,omitempty"`
	TTL     *int   `json:"ttl,omitempty"`
	Proxied *bool  `json:"proxied,omitempty"`
}

func (c cloudflare) Call(ctx context.Context, tool string, args json.RawMessage, _ string) (json.RawMessage, error) {
	switch tool {
	case "delete_dns_record", "preview_delete_dns_record":
		var input struct {
			ID       json.RawMessage `json:"id"`
			ZoneID   json.RawMessage `json:"zoneId"`
			RecordID json.RawMessage `json:"recordId"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		var zone, record string
		if len(input.ID) != 0 {
			var id string
			if len(input.ZoneID) != 0 || len(input.RecordID) != 0 || json.Unmarshal(input.ID, &id) != nil {
				return nil, ErrInput
			}
			var found bool
			zone, record, found = strings.Cut(id, "/")
			if !found {
				return nil, ErrInput
			}
		} else if json.Unmarshal(input.ZoneID, &zone) != nil || json.Unmarshal(input.RecordID, &record) != nil {
			return nil, ErrInput
		}
		return c.dns(ctx, tool, zone, record, cloudflareDNS{}, 1)
	case "get_zone_settings", "set_ssl_mode", "set_always_use_https", "set_origin_pull",
		"issue_origin_certificate", "list_origin_certificates", "preview_revoke_origin_certificate", "revoke_origin_certificate":
		return c.tls(ctx, tool, args)
	}
	var input struct {
		cloudflareDNS
		ZoneID    string `json:"zoneId"`
		RecordID  string `json:"recordId"`
		AccountID string `json:"accountId"`
		Kind      string `json:"kind"`
		Cursor    string `json:"cursor"`
	}
	if err := decodeArgs(args, &input); err != nil {
		return nil, err
	}
	if tool == "list_resources" {
		return c.resources(ctx, input.Kind, input.Cursor)
	}
	page, err := nextPage(input.Cursor)
	if err != nil {
		return nil, err
	}
	switch tool {
	case "get_account":
		var token struct {
			Status string `json:"status"`
		}
		if _, err := c.json(ctx, http.MethodGet, "/user/tokens/verify", nil, &token); err != nil {
			return nil, err
		}
		if token.Status != "active" {
			return nil, &UpstreamError{Status: http.StatusUnauthorized, VendorCode: "credential_rejected"}
		}
		zones, _, err := c.zones(ctx, 1)
		if err != nil {
			return nil, err
		}
		account := ""
		if len(zones) > 0 {
			account = zones[0].Account.Name
		}
		return json.Marshal(map[string]string{"account": account})
	case "get_billing":
		if input.AccountID == "" {
			zones, _, err := c.zones(ctx, 1)
			if err != nil {
				return nil, err
			}
			if len(zones) == 0 {
				return json.Marshal(OpsBilling{Status: "unsupported"})
			}
			input.AccountID = zones[0].Account.ID
		}
		if !validPathID(input.AccountID) {
			return nil, ErrInput
		}
		return c.billing(ctx, input.AccountID)
	case "list_dns_records", "get_dns_record", "create_dns_record", "update_dns_record":
		return c.dns(ctx, tool, input.ZoneID, input.RecordID, input.cloudflareDNS, page)
	default:
		return nil, ErrUnknownTool
	}
}

func (c cloudflare) resources(ctx context.Context, kind, cursor string) (json.RawMessage, error) {
	if kind != "" && kind != "domain" && kind != "dns_record" {
		return nil, ErrInput
	}
	zoneCursor, zoneIndex, dnsPage := cursor, 0, 1
	if parts := strings.Split(cursor, ":"); len(parts) != 1 {
		if kind == "domain" || len(parts) != 3 || parts[0] == "" || parts[2] == "" {
			return nil, ErrInput
		}
		var err error
		zoneCursor = parts[0]
		zoneIndex, err = strconv.Atoi(parts[1])
		if err != nil || zoneIndex < 0 || zoneIndex >= pageSize {
			return nil, ErrInput
		}
		dnsPage, err = nextPage(parts[2])
		if err != nil {
			return nil, err
		}
	}
	zonePage, err := nextPage(zoneCursor)
	if err != nil {
		return nil, err
	}
	zones, response, err := c.zones(ctx, zonePage)
	if err != nil {
		return nil, err
	}
	view := OpsResources{Status: "ok", Rows: []OpsResource{}}
	if zonePage < response.Info.Pages && zonePage < maxPage {
		view.Next = strconv.Itoa(zonePage + 1)
	}
	if kind == "domain" {
		view.Total = response.Info.Total
		for _, zone := range zones {
			view.Rows = append(view.Rows, zoneResource(zone))
		}
		return json.Marshal(view)
	}
	if zoneIndex >= len(zones) {
		return json.Marshal(view)
	}

	// Fetch one DNS page for one zone. The cursor resumes that zone or moves to the next one.
	zone := zones[zoneIndex]
	if !validPathID(zone.ID) {
		return nil, errBadReply
	}
	if kind == "" && dnsPage == 1 {
		view.Rows = append(view.Rows, zoneResource(zone))
	}
	if zoneIndex+1 < len(zones) {
		view.Next = fmt.Sprintf("%d:%d:1", zonePage, zoneIndex+1)
	}
	var records []struct {
		ID, Name, Type string
		ZoneID         string `json:"zone_id"`
	}
	dns, err := c.dnsRecords(ctx, zone.ID, dnsPage, &records)
	dnsRows := make([]OpsResource, 0, len(records))
	if err == nil {
		for _, record := range records {
			if !validPathID(record.ID) || (record.ZoneID != "" && record.ZoneID != zone.ID) ||
				strings.TrimSpace(record.Name) == "" || strings.TrimSpace(record.Type) == "" {
				err = errBadReply
				break
			}
			dnsRows = append(dnsRows, OpsResource{
				ID: zone.ID + "/" + record.ID, Kind: "dns_record", Name: record.Name + " · " + record.Type,
				Actions: []string{"delete"},
			})
		}
	}
	if err != nil {
		if kind == "dns_record" {
			return nil, err
		}
		view.Status = "partial"
		view.Code = toolFailure(err, false).Error()
		return json.Marshal(view)
	}
	view.Rows = append(view.Rows, dnsRows...)
	if response.Info.Total == 1 {
		view.Total = dns.Info.Total
		if kind == "" {
			view.Total++
		}
	}
	if dnsPage < dns.Info.Pages && dnsPage < maxPage {
		view.Next = fmt.Sprintf("%d:%d:%d", zonePage, zoneIndex, dnsPage+1)
	}
	return json.Marshal(view)
}

func zoneResource(zone cloudflareZone) OpsResource {
	return OpsResource{ID: zone.ID, Name: zone.Name, State: zone.Status, Kind: "domain", Actions: []string{}}
}

func validPathID(id string) bool {
	if id == "" || len(id) > 255 || id == "." || id == ".." || strings.ContainsAny(id, "/\\?#%") {
		return false
	}
	return strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) == -1
}

func (c cloudflare) dns(ctx context.Context, tool, zone, record string, input cloudflareDNS, page int) (json.RawMessage, error) {
	if !validPathID(zone) {
		return nil, ErrInput
	}
	if tool == "list_dns_records" {
		result, err := c.dnsRecords(ctx, zone, page, nil)
		if err != nil {
			return nil, err
		}
		next := ""
		if page < result.Info.Pages && page < maxPage {
			next = strconv.Itoa(page + 1)
		}
		return json.Marshal(map[string]any{"rows": result.Result, "next": next, "total": result.Info.Total})
	}
	base := "/zones/" + url.PathEscape(zone) + "/dns_records"
	path, method := base, http.MethodGet
	var body []byte
	switch tool {
	case "create_dns_record":
		if input.Name == "" || input.Type == "" || input.Content == "" {
			return nil, ErrInput
		}
		method = http.MethodPost
	case "get_dns_record", "delete_dns_record", "preview_delete_dns_record", "update_dns_record":
		if !validPathID(record) {
			return nil, ErrInput
		}
		path += "/" + url.PathEscape(record)
		if tool == "update_dns_record" {
			method = http.MethodPatch
		}
		if tool == "delete_dns_record" {
			method = http.MethodDelete
		}
	}
	if method == http.MethodPost || method == http.MethodPatch {
		body, _ = json.Marshal(input)
	}
	result, err := c.json(ctx, method, path, body, nil)
	if tool == "preview_delete_dns_record" && result.httpStatus == http.StatusNotFound {
		return nil, errDNSRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	if tool == "preview_delete_dns_record" {
		return dnsDeletionPreview(result.Result, zone, record)
	}
	if tool == "create_dns_record" {
		return createdDNSRecord(result.Result, zone)
	}
	return result.Result, nil
}

func (c cloudflare) dnsRecords(ctx context.Context, zone string, page int, records any) (cloudflareResponse, error) {
	path := fmt.Sprintf("/zones/%s/dns_records?per_page=%d&page=%d", url.PathEscape(zone), pageSize, page)
	return c.json(ctx, http.MethodGet, path, nil, records)
}

// createdDNSRecord keeps every field of the reply and adds the new record's ID.
func createdDNSRecord(raw json.RawMessage, zone string) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	var record struct {
		ID     string `json:"id"`
		ZoneID string `json:"zone_id"`
	}
	if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(raw, &record) != nil ||
		!validPathID(record.ID) || (record.ZoneID != "" && record.ZoneID != zone) {
		// The POST succeeded, so a record may exist.
		return nil, errUncertainOutcome
	}
	created, err := json.Marshal([]OpsCreated{{Kind: "dns_record", ID: zone + "/" + record.ID}})
	if err != nil {
		return nil, err
	}
	fields["created"] = created
	return json.Marshal(fields)
}

func dnsDeletionPreview(raw json.RawMessage, zone, record string) (json.RawMessage, error) {
	var target struct {
		ID, Name, Type, Content string
		ZoneID                  string `json:"zone_id"`
	}
	if json.Unmarshal(raw, &target) != nil {
		return nil, errUncertainOutcome
	}
	if target.ID != record ||
		(target.ZoneID != "" && target.ZoneID != zone) ||
		strings.TrimSpace(target.Name) == "" || strings.TrimSpace(target.Type) == "" {
		return nil, errBadReply
	}
	return json.Marshal(struct {
		Summary LocalText        `json:"summary"`
		Lines   []LocalText      `json:"lines"`
		Deletes []OpsPreviewItem `json:"deletes"`
	}{
		Summary: LocalText{ZH: "删除解析记录", EN: "Delete DNS record"},
		Lines:   []LocalText{},
		Deletes: []OpsPreviewItem{{
			ID:     zone + "/" + target.ID,
			Kind:   "dns_record",
			Name:   target.Name,
			Detail: &LocalText{ZH: target.Type + "，" + target.Content, EN: target.Type + ", " + target.Content},
		}},
	})
}

func (c cloudflare) zones(ctx context.Context, page int) ([]cloudflareZone, cloudflareResponse, error) {
	var zones []cloudflareZone
	path := fmt.Sprintf("/zones?per_page=%d&page=%d", pageSize, page)
	response, err := c.json(ctx, http.MethodGet, path, nil, &zones)
	return zones, response, err
}

func (c cloudflare) json(ctx context.Context, method, path string, body []byte, result any) (cloudflareResponse, error) {
	var envelope cloudflareResponse
	req, err := apiRequest(ctx, method, "https://api.cloudflare.com/client/v4"+path, body)
	if err != nil {
		return envelope, err
	}
	status, data, err := c.request(req)
	envelope.httpStatus = status
	if err != nil {
		return envelope, err
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		if status < 200 || status >= 300 {
			return envelope, &UpstreamError{Status: status}
		}
		return envelope, errUncertainOutcome
	}
	if status < 200 || status >= 300 || !envelope.Success {
		failure := &UpstreamError{Status: status}
		if len(envelope.Errors) > 0 {
			failure.VendorCode = string(envelope.Errors[0].Code)
			failure.Reason = envelope.Errors[0].Message
			switch failure.VendorCode {
			case "10000", "10001", "9109", "10003":
				failure.Status = http.StatusForbidden
			}
		}
		return envelope, failure
	}
	if result != nil && json.Unmarshal(envelope.Result, result) != nil {
		return envelope, errUncertainOutcome
	}
	return envelope, nil
}

type cloudflareUsage struct {
	Cost     json.Number `json:"BilledCost"`
	Currency string      `json:"BillingCurrency"`
	Service  string      `json:"ServiceName"`
}

func (c cloudflare) billing(ctx context.Context, account string) (json.RawMessage, error) {
	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	const date = "2006-01-02"
	path := "/accounts/" + url.PathEscape(account) + "/billable-usage"
	var current, last []cloudflareUsage
	if _, err := c.json(ctx, http.MethodGet, path+"?from="+monthStart.Format(date)+"&to="+now.Format(date), nil, &current); err != nil {
		return nil, err
	}
	if _, err := c.json(ctx, http.MethodGet, path+"?from="+monthStart.AddDate(0, -1, 0).Format(date)+"&to="+monthStart.Format(date), nil, &last); err != nil {
		return nil, err
	}
	thisMonth, items := sumCloudflareUsage(current)
	lastMonth, _ := sumCloudflareUsage(last)
	view := OpsBilling{Status: "ok", MonthToDate: thisMonth, LastMonth: lastMonth, Items: items, FetchedAt: now.Format(time.RFC3339)}
	if thisMonth != nil {
		days := monthStart.AddDate(0, 1, -1).Day()
		view.Forecast = &Money{Currency: thisMonth.Currency, AmountMinor: thisMonth.AmountMinor * int64(days) / int64(now.Day())}
	}
	return json.Marshal(view)
}

func sumCloudflareUsage(rows []cloudflareUsage) (*Money, []OpsBillItem) {
	total := Money{}
	byService := make(map[string]int64)
	for _, row := range rows {
		cost := moneyMinor(row.Cost, 1, row.Currency)
		if cost == nil {
			continue
		}
		if total.Currency != "" && total.Currency != cost.Currency {
			return nil, nil
		}
		total.Currency = cost.Currency
		total.AmountMinor += cost.AmountMinor
		byService[row.Service] += cost.AmountMinor
	}
	if total.Currency == "" {
		return nil, nil
	}
	items := make([]OpsBillItem, 0, len(byService))
	for name, amount := range byService {
		items = append(items, OpsBillItem{Label: name, Amount: Money{Currency: total.Currency, AmountMinor: amount}})
	}
	slices.SortFunc(items, func(a, b OpsBillItem) int {
		if order := cmp.Compare(b.Amount.AmountMinor, a.Amount.AmountMinor); order != 0 {
			return order
		}
		return cmp.Compare(a.Label, b.Label)
	})
	return &total, items[:min(len(items), 20)]
}
