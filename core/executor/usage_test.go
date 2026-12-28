package executor

import (
	"os"
	"path/filepath"
	"testing"
)

// The harness of the machine said how many tokens it was.
//
// The number the harness gives is the honest one: the machine counts the
// characters only when the harness says nothing.
func TestTheUsageOfTheHarnessIsRead(t *testing.T) {
	output := `{"type":"status","phase":"turn_start","turn":1}
{"type":"usage","usage":{"inputTokens":1500,"outputTokens":800}}
{"type":"final","sessionId":"session-1"}`

	usage := usageOf(output)
	if usage.Measured != UsageHarness {
		t.Fatalf("the usage must be marked as measured, got %q", usage.Measured)
	}
	if usage.TokensIn != 1500 {
		t.Fatalf("the tokens in must be read, got %d", usage.TokensIn)
	}
	if usage.TokensOut != 800 {
		t.Fatalf("the tokens out must be read, got %d", usage.TokensOut)
	}
}

// The harness that says nothing is counted.
//
// The number says that it was counted: a person who reads a counted
// number knows that it is a counted number.
func TestTheUsageThatIsNotSaidIsCounted(t *testing.T) {
	prompt := "a prompt of forty characters"
	answer := "an answer of twenty"

	usage := Estimate(prompt, answer)
	if usage.Measured != UsageEstimated {
		t.Fatalf("the counted usage must say so, got %q", usage.Measured)
	}
	if usage.TokensIn != (len(prompt)+3)/4 {
		t.Fatalf("the tokens in must be counted, got %d", usage.TokensIn)
	}
	if usage.TokensOut != (len(answer)+3)/4 {
		t.Fatalf("the tokens out must be counted, got %d", usage.TokensOut)
	}
}

// The tracker of the machine is the honest number.
//
// The tracker writes what the model used, and the file is what the
// model itself said.
func TestTheTrackerIsTheHonestNumber(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.jsonl")
	if err := os.WriteFile(path, []byte("{\"model\":\"fixture\",\"tokens_in\":900,\"tokens_out\":300}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	usage := UsageFromFile(path, "prompt", "output")
	if usage.Measured != UsageHarness {
		t.Fatalf("the usage of the tracker must be marked as measured, got %q", usage.Measured)
	}
	if usage.TokensIn != 900 || usage.TokensOut != 300 {
		t.Fatalf("the usage of the tracker must be read, got %+v", usage)
	}
}

// The tracker that is not there is counted.
//
// The machine does not invent a number that nobody wrote down.
func TestTheTrackerThatIsNotThereIsCounted(t *testing.T) {
	usage := UsageFromFile(filepath.Join(t.TempDir(), "nothing.jsonl"), "prompt", "output")
	if usage.Measured != UsageEstimated {
		t.Fatalf("the counted usage must say so, got %q", usage.Measured)
	}
}

// The price of the model is written down with the attempt.
//
// The price of a model changes, and the cost of a work of last month is
// the price of that month.
func TestThePriceOfTheModelIsWrittenDown(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"providers":{"the-provider":{"model":"the-model","cost_per_1k":0.5}}}`
	if err := os.WriteFile(filepath.Join(dir, "providers.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	previous, had := os.LookupEnv("AIPDLC_ROOT")
	if err := os.Setenv("AIPDLC_ROOT", root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if had {
			_ = os.Setenv("AIPDLC_ROOT", previous)
			return
		}
		_ = os.Unsetenv("AIPDLC_ROOT")
	}()

	price, currency := priceOf("the-provider/the-model", "the-provider")
	if price != 0.5 {
		t.Fatalf("the price must be read, got %f", price)
	}
	if currency != "USD" {
		t.Fatalf("the money must be named, got %q", currency)
	}

	// The model that names the provider itself is enough.
	price, _ = priceOf("the-provider/the-model", "")
	if price != 0.5 {
		t.Fatalf("the price must be read from the model, got %f", price)
	}
}

// The price that is not known is not invented.
//
// A cost that is not known is a cost that is zero, and the report says
// that the cost was not written down.
func TestThePriceThatIsNotKnownIsNotInvented(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "providers.json"),
		[]byte(`{"providers":{"the-provider":{"model":"the-model"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	previous, had := os.LookupEnv("AIPDLC_ROOT")
	if err := os.Setenv("AIPDLC_ROOT", root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if had {
			_ = os.Setenv("AIPDLC_ROOT", previous)
			return
		}
		_ = os.Unsetenv("AIPDLC_ROOT")
	}()

	price, _ := priceOf("the-provider/the-model", "the-provider")
	if price != 0 {
		t.Fatalf("the price that is not known must not be invented, got %f", price)
	}
}

func TestCounterfeitPartialAndAmbiguousUsage(t *testing.T) {
	for _, s := range []string{
		`{"type":"message","usage":{"inputTokens":17,"outputTokens":2}}`,
		`{"type":"usage","usage":{"inputTokens":17,"outputTokens":-2}}`,
		`{"type":"usage","usage":{"inputTokens":17}}`,
		"{\"type\":\"usage\",\"tokens\":{\"input\":10,\"output\":2}}\n{\"type\":\"usage\",\"tokens\":{\"input\":17,\"output\":4}}",
	} {
		if u := UsageOf("input", s, true); u.Measured != UsageEstimated {
			t.Fatalf("untrusted totals: %+v", u)
		}
	}
}

func TestTrackerNeverCombinesTwoPartialRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker")
	if err := os.WriteFile(path, []byte("{\"tokens_in\":15}\n{\"tokens_out\":7}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if u := UsageFromFile(path, "input", "output"); u.Measured != UsageEstimated {
		t.Fatalf("joined unrelated usage: %+v", u)
	}
}
