package common

type Opts struct {
	DeleteFlag    bool
	NoInteractive bool
	Verbose       bool
	ClusterName   string
	WebhookURL    string
	Channel       string
	Token         string
	GroupBy       string
	ShowReason    bool
	Namespaced    bool
	// IncludeCRDs adds CRD-backed resources (such as ServiceMonitors) to the "all" results.
	IncludeCRDs bool
}
