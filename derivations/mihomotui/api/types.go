package api

type Proxy struct {
	Name           string         `json:"name"`
	Type           string         `json:"type"`
	Now            string         `json:"now,omitempty"`
	All            []string       `json:"all,omitempty"`
	Fixed          string         `json:"fixed,omitempty"`
	Hidden         bool           `json:"hidden,omitempty"`
	Icon           string         `json:"icon,omitempty"`
	TestURL        string         `json:"testUrl,omitempty"`
	ExpectedStatus string         `json:"expectedStatus,omitempty"`
	Alive          bool           `json:"alive,omitempty"`
	UDP            bool           `json:"udp,omitempty"`
	UOT            bool           `json:"uot,omitempty"`
	XUDP           bool           `json:"xudp,omitempty"`
	TFO            bool           `json:"tfo,omitempty"`
	MPTCP          bool           `json:"mptcp,omitempty"`
	SMUX           bool           `json:"smux,omitempty"`
	ProviderName   string         `json:"provider-name,omitempty"`
	DialerProxy    string         `json:"dialer-proxy,omitempty"`
	History        []DelaySample  `json:"history,omitempty"`
	Extra          map[string]any `json:"extra,omitempty"`
}

type SubscriptionInfo struct {
	Upload   int64 `json:"Upload"`
	Download int64 `json:"Download"`
	Total    int64 `json:"Total"`
	Expire   int64 `json:"Expire"`
}

type ProxyProvider struct {
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	VehicleType      string            `json:"vehicleType"`
	Proxies          []Proxy           `json:"proxies"`
	TestURL          string            `json:"testUrl,omitempty"`
	ExpectedStatus   string            `json:"expectedStatus,omitempty"`
	UpdatedAt        string            `json:"updatedAt,omitempty"`
	SubscriptionInfo *SubscriptionInfo `json:"subscriptionInfo,omitempty"`
}

type ProxyProvidersResp struct {
	Providers map[string]ProxyProvider `json:"providers"`
}

type VersionInfo struct {
	Meta    bool   `json:"meta"`
	Version string `json:"version"`
}

type DelaySample struct {
	Time      string `json:"time"`
	Delay     int    `json:"delay"`
	MeanDelay int    `json:"meanDelay,omitempty"`
}

type ProxiesResp struct {
	Proxies map[string]Proxy `json:"proxies"`
}

type GroupsResp struct {
	Proxies []Proxy `json:"proxies"`
}

type DelayResp struct {
	Delay   int    `json:"delay"`
	Message string `json:"message,omitempty"`
}

type GroupDelayResp map[string]int

type Connection struct {
	ID          string   `json:"id"`
	Metadata    ConnMeta `json:"metadata"`
	Upload      int64    `json:"upload"`
	Download    int64    `json:"download"`
	Start       string   `json:"start"`
	Chains      []string `json:"chains"`
	Rule        string   `json:"rule"`
	RulePayload string   `json:"rulePayload"`
}

type ConnMeta struct {
	Network           string `json:"network"`
	Type              string `json:"type"`
	SourceIP          string `json:"sourceIP"`
	DestinationIP     string `json:"destinationIP"`
	SourcePort        string `json:"sourcePort"`
	DestinationPort   string `json:"destinationPort"`
	InboundName       string `json:"inboundName,omitempty"`
	RematchName       string `json:"rematchName,omitempty"`
	Host              string `json:"host"`
	SniffHost         string `json:"sniffHost,omitempty"`
	DNSMode           string `json:"dnsMode,omitempty"`
	Process           string `json:"process,omitempty"`
	ProcessPath       string `json:"processPath"`
	RemoteDestination string `json:"remoteDestination,omitempty"`
}

type ConnectionsSnapshot struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Memory        uint64       `json:"memory,omitempty"`
	Connections   []Connection `json:"connections"`
}

type LogEntry struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
}

type Traffic struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

type Memory struct {
	Inuse   uint64 `json:"inuse"`
	Oslimit uint64 `json:"oslimit"`
}

type Rule struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
	Proxy   string `json:"proxy"`
	Size    int    `json:"size,omitempty"`
}

type RulesResp struct {
	Rules []Rule `json:"rules"`
}

type RuleProvider struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	VehicleType string `json:"vehicleType"`
	Behavior    string `json:"behavior"`
	Format      string `json:"format,omitempty"`
	RuleCount   int    `json:"ruleCount"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type RuleProvidersResp struct {
	Providers map[string]RuleProvider `json:"providers"`
}

type DNSQuestion struct {
	Name  string `json:"Name"`
	Qtype int    `json:"Qtype"`
}

type DNSAnswer struct {
	Name string `json:"name"`
	Type int    `json:"type"`
	TTL  int    `json:"TTL"`
	Data string `json:"data"`
}

type DNSQueryResp struct {
	Status   int           `json:"Status"`
	Question []DNSQuestion `json:"Question"`
	Answer   []DNSAnswer   `json:"Answer"`
}

type Tun struct {
	Enable       bool   `json:"enable"`
	Device       string `json:"device,omitempty"`
	Stack        string `json:"stack,omitempty"`
	AutoRoute    bool   `json:"auto-route,omitempty"`
	AutoRedirect bool   `json:"auto-redirect,omitempty"`
}

type Config struct {
	Port            int    `json:"port"`
	SocksPort       int    `json:"socks-port"`
	MixedPort       int    `json:"mixed-port"`
	Mode            string `json:"mode"`
	LogLevel        string `json:"log-level"`
	AllowLan        bool   `json:"allow-lan"`
	Tun             Tun    `json:"tun"`
	IPv6            bool   `json:"ipv6"`
	UnifiedDelay    bool   `json:"unified-delay"`
	Sniffing        bool   `json:"sniffing"`
	TCPConcurrent   bool   `json:"tcp-concurrent"`
	FindProcessMode string `json:"find-process-mode"`
	GeodataMode     bool   `json:"geodata-mode"`
	GeoAutoUpdate   bool   `json:"geo-auto-update"`
}
