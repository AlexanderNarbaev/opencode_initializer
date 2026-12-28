package executor

import (
	"encoding/json"
	"os"
	"strings"

	"opencode-initializer/core/model"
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
	var total Usage
	for _, line := range strings.Split(output, "\n") {
		var event struct {
			Type   string          `json:"type"`
			Usage  map[string]*int `json:"usage"`
			Tokens map[string]*int `json:"tokens"`
		}
		if json.Unmarshal([]byte(line), &event) != nil || (event.Type != "" && event.Type != "usage") {
			continue
		}
		if event.Usage == nil && event.Tokens == nil {
			continue
		}
		// Multiple totals can be cumulative or incremental. Never double count.
		if total.Measured != "" || (event.Usage != nil && event.Tokens != nil) {
			return Usage{}
		}
		values := event.Usage
		pairs := [][2]string{{"inputTokens", "outputTokens"}, {"promptTokens", "outputTokens"}, {"input_tokens", "output_tokens"}}
		if event.Tokens != nil {
			values = event.Tokens
			pairs = [][2]string{{"input", "output"}}
		}
		for _, pair := range pairs {
			in := values[pair[0]]
			out := values[pair[1]]
			if in != nil && out != nil && *in > 0 && *out >= 0 && *in <= 1<<30 && *out <= 1<<30 {
				if total.Measured != "" {
					return Usage{}
				}
				total = Usage{TokensIn: *in, TokensOut: *out, Measured: UsageHarness}
			}
		}
		if total.Measured == "" {
			return Usage{}
		}
	}
	return total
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

	// Parse the last complete row independently. Never inherit a counter
	// from an earlier request when one field is absent.
	type trackerRow struct {
		TokensIn  *int `json:"tokens_in"`
		TokensOut *int `json:"tokens_out"`
		Input     *int `json:"input"`
		Output    *int `json:"output"`
	}
	var last trackerRow
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		last = trackerRow{}
		if json.Unmarshal([]byte(line), &last) != nil {
			return Estimate(prompt, output)
		}
	}
	for _, pair := range [][2]*int{{last.TokensIn, last.TokensOut}, {last.Input, last.Output}} {
		in, out := pair[0], pair[1]
		if in != nil && out != nil && *in > 0 && *out >= 0 && *in <= 1<<30 && *out <= 1<<30 {
			return Usage{TokensIn: *in, TokensOut: *out, Measured: UsageHarness}
		}
	}
	return Estimate(prompt, output)
}

// priceOf says what the model cost for a thousand tokens.
//
// The price is read out of the registry of the providers, and the
// registry is read in one place only — the boundary before the model.
// The executor asks the boundary what the model costs and does not know
// how the answer is found.
//
// The model that is not known has no price, and the number is not
// invented: a cost that is not known is a cost that is zero, and the
// report says that the cost was not written down.
func priceOf(modelName, route string) (float64, string) {
	name := route
	if name == "" {
		name = providerOfModel(modelName)
	}
	if name == "" {
		return 0, ""
	}
	return model.PriceOf(repoRoot(), name)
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
