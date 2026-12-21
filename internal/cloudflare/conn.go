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
)

type Requester func(*http.Request) (*http.Response, error)

type tokenHeader struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

type transport struct {
	do     Requester
	host   string
	header tokenHeader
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

func defaultRequester() Requester {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxResponseHeaderBytes = 64 << 10
	client := &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client.Do
}

func (e *UpstreamError) Error() string {
	return "ops upstream status " + strconv.Itoa(e.Status)
}

func redactJSON(data []byte, credential *OpsCredential) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errUncertainOutcome
	}
	var fields [][]byte
	credential.Visit(func(field []byte) { fields = append(fields, field) })
	return json.Marshal(redact(value, fields...))
}

func (tr transport) request(req *http.Request, credential *OpsCredential) (int, []byte, error) {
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
	clean, err := redactJSON(body, credential)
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

func tokenRequest(ctx context.Context, method, endpoint string, body []byte, config tokenHeader, cred *OpsCredential) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrInput
	}
	req.Header.Set(config.Name, config.Prefix+string(cred.Bytes("token")))
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}
