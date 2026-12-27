package executor

import (
	"encoding/json"
	"os"
	"strings"
)

// Usage is what the work of the attempt cost.
//
// The usage is the volume of the work of the attempt: the tokens the
// model read and the tokens the model wrote. The harness of the machine
// does not always say how many tokens it was, and the machine must not
// guess silently: the number it writes down says where it came from.
type Usage struct {
	// TokensIn are the tokens the model read.
	TokensIn int `json:"tokens_in,omitempty"`

	// TokensOut are the tokens the model wrote.
	TokensOut int `json:"tokens_out,omitempty"`

	// Measured says where the number came from.
	//
	// "harness" — the harness of the machine said it;
	// "estimated" — the machine counted the characters and divided by
	// four, and it says so.
	Measured string `json:"measured,omitempty"`
}

// The ways the usage can be known.
const (
	UsageHarness   = "harness"
	UsageEstimated = "estimated"
)

// usageOf reads the usage out of the answer of the harness.
//
// The harness of the machine answers with the events of the run when it
// is asked for them, and the events carry the usage of the model when
// the model says it. The answer is read, and what is not said is
// counted — and the number says that it was counted.
func usageOf(output string) Usage {
	usage := Usage{}

	// The usage of the model is looked for in the events of the run.
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var event struct {
			Type  string `json:"type"`
			Usage *struct {
				InputTokens  int `json:"inputTokens"`
				OutputTokens int `json:"outputTokens"`
				PromptTokens int `json:"promptTokens"`
				TotalTokens  int `json:"totalTokens"`
			} `json:"usage"`
			Tokens *struct {
				Input  int `json:"input"`
				Output int `json:"output"`
			} `json:"tokens"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Usage == nil && event.Tokens == nil {
			continue
		}
		if event.Usage != nil {
			usage.TokensIn = event.Usage.InputTokens
			if usage.TokensIn == 0 {
				usage.TokensIn = event.Usage.PromptTokens
			}
			usage.TokensOut = event.Usage.OutputTokens
		}
		if event.Tokens != nil {
			usage.TokensIn = event.Tokens.Input
			usage.TokensOut = event.Tokens.Output
		}
		if usage.TokensIn > 0 || usage.TokensOut > 0 {
			usage.Measured = UsageHarness
			return usage
		}
	}

	return usage
}

// Estimate counts the tokens of the work by its size.
//
// The machine counts the characters and divides by four: a token is
// about four characters of the text of the model, and the number is
// close enough to say what the work cost.
//
// The number is **marked** as counted and not as measured. The report
// of the cost says where the number came from, and a person who reads
// a counted number knows that it is a counted number.
func Estimate(prompt, output string) Usage {
	return Usage{
		TokensIn:  estimateTokens(prompt),
		TokensOut: estimateTokens(output),
		Measured:  UsageEstimated,
	}
}

// estimateTokens says how many tokens the text holds.
func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return (len(text) + 3) / 4
}

// UsageOf reads the usage of the work out of the answer of the harness.
//
// The harness of the machine is asked for the events of the run when it
// is asked for them, and the usage is read out of them. The harness
// that does not say is counted, and the number says that it was
// counted.
func UsageOf(prompt, output string, events bool) Usage {
	if events {
		usage := usageOf(output)
		if usage.Measured == UsageHarness {
			return usage
		}
	}
	return Estimate(prompt, output)
}

// UsageFromFile reads the usage out of the file of the tracker.
//
// The tracker of the machine writes what the model used, and the file
// is the honest number: it is what the model itself said. The file that
// is not there means that the tracker is not here, and the usage is
// counted instead.
func UsageFromFile(path, prompt, output string) Usage {
	if path == "" {
		return Estimate(prompt, output)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Estimate(prompt, output)
	}

	var last struct {
		TokensIn  int `json:"tokens_in"`
		TokensOut int `json:"tokens_out"`
		Input     int `json:"input"`
		Output    int `json:"output"`
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		if err := json.Unmarshal([]byte(line), &last); err != nil {
			continue
		}
	}

	tokensIn := last.TokensIn
	if tokensIn == 0 {
		tokensIn = last.Input
	}
	tokensOut := last.TokensOut
	if tokensOut == 0 {
		tokensOut = last.Output
	}
	if tokensIn == 0 && tokensOut == 0 {
		return Estimate(prompt, output)
	}
	return Usage{
		TokensIn:  tokensIn,
		TokensOut: tokensOut,
		Measured:  UsageHarness,
	}
}

// priceOf says what the model cost for a thousand tokens.
//
// The price is the price of the provider of the route, and the price of
// a prepaid plan is zero: the work is paid for in advance, and a token
// of a prepaid plan is not a token that is paid for by the token.
//
// The model that is not known has no price, and the number is not
// invented: a cost that is not known is a cost that is zero, and the
// report says that the cost was not written down.
func priceOf(model, route string) (float64, string) {
	providers := readProviders()

	name := route
	if name == "" {
		name = providerOfModel(model)
	}
	if name == "" {
		return 0, ""
	}

	provider, found := providers[name]
	if !found {
		return 0, ""
	}
	fields, ok := provider.(map[string]any)
	if !ok {
		return 0, ""
	}
	price, found := fields["cost_per_1k"]
	if !found {
		return 0, ""
	}
	switch value := price.(type) {
	case float64:
		return value, "USD"
	case int:
		return float64(value), "USD"
	}
	return 0, ""
}

// providerOfModel says the provider of the model.
//
// The model of the work carries the name of the provider in front of it
// — "deepseek/deepseek-v4-pro" — and the name before the slash is the
// provider.
func providerOfModel(model string) string {
	if model == "" {
		return ""
	}
	for i := 0; i < len(model); i++ {
		if model[i] == '/' {
			return model[:i]
		}
	}
	return ""
}
