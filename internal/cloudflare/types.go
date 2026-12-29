package cloudflare

type LocalText struct {
	ZH string `json:"zh"`
	EN string `json:"en"`
}

type Money struct {
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

type OpsPolicy struct {
	Read    string `json:"read"`
	Write   string `json:"write"`
	Cost    string `json:"cost"`
	Delete  string `json:"delete"`
	Unrated string `json:"unrated"`
}

type OpsKindCount struct {
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Count  *int   `json:"count,omitempty"`
}

type OpsResources struct {
	Kinds     []OpsKindCount `json:"kinds,omitempty"`
	Access    string         `json:"access,omitempty"`
	Name      string         `json:"name,omitempty"`
	Policy    *OpsPolicy     `json:"policy,omitempty"`
	Status    string         `json:"status"`
	Code      string         `json:"code,omitempty"`
	Total     int            `json:"total"`
	Rows      []OpsResource  `json:"rows"`
	Next      string         `json:"next,omitempty"`
	FetchedAt string         `json:"fetchedAt"`
}

type OpsTerminal struct {
	State    string `json:"state"`
	ServerID string `json:"serverId,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Address  string `json:"address"`
	Name     string `json:"name,omitempty"`
	Joinable bool   `json:"joinable"`
}

type OpsResource struct {
	Terminal        *OpsTerminal `json:"terminal,omitempty"`
	PublicAddresses []string     `json:"publicAddresses,omitempty"`
	ID              string       `json:"id"`
	Kind            string       `json:"kind"`
	Name            string       `json:"name"`
	State           string       `json:"state"`
	Region          string       `json:"region,omitempty"`
	Monthly         *Money       `json:"monthly,omitempty"`
	Detail          string       `json:"detail,omitempty"`
	DeviceID        string       `json:"deviceId,omitempty"`
	KiteManaged     bool         `json:"kiteManaged,omitempty"`
	Actions         []string     `json:"actions"`
}

type OpsBillItem struct {
	Label  string `json:"label"`
	Amount Money  `json:"amount"`
}

type OpsBilling struct {
	Status      string        `json:"status"`
	Balance     *Money        `json:"balance,omitempty"`
	MonthToDate *Money        `json:"monthToDate,omitempty"`
	Forecast    *Money        `json:"forecast,omitempty"`
	LastMonth   *Money        `json:"lastMonth,omitempty"`
	Items       []OpsBillItem `json:"items,omitempty"`
	FetchedAt   string        `json:"fetchedAt"`
}

type OpsQuote struct {
	BandwidthPer    string `json:"bandwidthPer,omitempty"`
	Unit            Money  `json:"unit"`
	Per             string `json:"per"`
	Bandwidth       *Money `json:"bandwidth,omitempty"`
	MonthlyEstimate *Money `json:"monthlyEstimate,omitempty"`
	RevalidatedAt   string `json:"revalidatedAt,omitempty"`
}

type OpsPreviewItem struct {
	ID      string     `json:"id,omitempty"`
	Kind    string     `json:"kind"`
	Name    string     `json:"name"`
	Detail  *LocalText `json:"detail,omitempty"`
	Note    *LocalText `json:"note,omitempty"`
	Cost    *Money     `json:"cost,omitempty"`
	CostPer string     `json:"costPer,omitempty"`
}

// OpsCreated names a resource a call created. A deletion preview of the same
// resource carries the same ID.
type OpsCreated struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type OpsPreview struct {
	Summary     LocalText        `json:"summary"`
	Lines       []LocalText      `json:"lines"`
	Quote       *OpsQuote        `json:"quote,omitempty"`
	Deletes     []OpsPreviewItem `json:"deletes,omitempty"`
	KeepsBilled []OpsPreviewItem `json:"keepsBilled,omitempty"`
	KeepsFree   []OpsPreviewItem `json:"keepsFree,omitempty"`
	Reason      string           `json:"reason,omitempty"`
	PreviewHash string           `json:"previewHash"`
}
