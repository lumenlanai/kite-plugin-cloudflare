package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"time"

	"github.com/lumenlanai/kite/pluginsdk/server"
)

type Requester func(*http.Request) (*http.Response, error)

type transport struct {
	do   Requester
	host string
}

type UpstreamError struct {
	Status     int
	VendorCode string
	Reason     string
}

var (
	errUncertainOutcome  = errors.New("could not confirm ops upstream outcome")
	errDNSRecordNotFound = errors.New("DNS record not found during deletion preview")
	errBadReply          = errors.New("invalid ops upstream response")
	ErrInput             = errors.New("mcp_input_invalid")
	ErrUnknownTool       = errors.New("mcp_tool_unknown")
)

const responseLimit = 1 << 20

// send hands a request to the host of the tool call that built it. The host
// adds the account token and returns redirects as they are.
func send(req *http.Request) (*http.Response, error) {
	client := &http.Client{
		Transport: server.Transport(req.Context()),
		Timeout:   60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client.Do(req)
}

func (e *UpstreamError) Error() string {
	return "ops upstream status " + strconv.Itoa(e.Status)
}

// normalizeJSON re-encodes a vendor reply, rejecting anything that is not JSON.
func normalizeJSON(data []byte) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errUncertainOutcome
	}
	return json.Marshal(value)
}

func (tr transport) request(req *http.Request) (int, []byte, error) {
	if req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Hostname() != tr.host {
		return 0, nil, ErrInput
	}
	resp, err := tr.do(req)
	if err != nil {
		// Transport errors may include details from the original request.
		return 0, nil, errUncertainOutcome
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	success := status >= 200 && status < 300
	body, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	defer clear(body)
	if err != nil || len(body) > responseLimit {
		if !success {
			return status, []byte("{}"), nil
		}
		return status, nil, errUncertainOutcome
	}
	if status == http.StatusNoContent || status == http.StatusResetContent {
		return status, []byte("{}"), nil
	}
	clean, err := normalizeJSON(body)
	if err != nil && !success {
		return status, []byte("{}"), nil
	}
	return status, clean, err
}

func decodeArgs(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return ErrInput
	}
	return nil
}

func moneyMinor(value json.Number, scale int64, currency string) *Money {
	number, ok := new(big.Rat).SetString(string(value))
	if !ok || currency == "" {
		return nil
	}
	number.Mul(number, new(big.Rat).SetInt64(scale*100))
	whole, remainder := new(big.Int), new(big.Int)
	whole.QuoRem(number.Num(), number.Denom(), remainder)
	if remainder.Abs(remainder).Lsh(remainder, 1).Cmp(number.Denom()) >= 0 {
		whole.Add(whole, big.NewInt(int64(number.Sign())))
	}
	if !whole.IsInt64() {
		return nil
	}
	return &Money{AmountMinor: whole.Int64(), Currency: currency}
}

const maxPage = 10000

func nextPage(cursor string) (int, error) {
	if cursor == "" {
		return 1, nil
	}
	page, err := strconv.Atoi(cursor)
	if err != nil || page <= 0 || page > maxPage {
		return 0, ErrInput
	}
	return page, nil
}

func apiRequest(ctx context.Context, method, endpoint string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrInput
	}
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}
