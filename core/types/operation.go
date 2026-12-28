package types

// Operation describes one action performed for an attempt.
type Operation struct {
	Version       string  `json:"version"`
	ID            string  `json:"id"`
	RunRef        string  `json:"run_ref"`
	Capability    string  `json:"capability"`
	Environment   string  `json:"environment"`
	Executor      string  `json:"executor"`
	Model         string  `json:"model,omitempty"`
	Way           string  `json:"way,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	StartedAt     string  `json:"started_at,omitempty"`
	FinishedAt    string  `json:"finished_at,omitempty"`
	Status        string  `json:"status"`
	Currency      string  `json:"currency,omitempty"`
	CostPer1k     float64 `json:"cost_per_1k,omitempty"`
	TokensIn      int     `json:"tokens_in,omitempty"`
	TokensOut     int     `json:"tokens_out,omitempty"`
	UsageMeasured string  `json:"usage_measured,omitempty"`
	Risk          int     `json:"risk,omitempty"`
}
