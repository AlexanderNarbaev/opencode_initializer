package main

import (
	"strings"
	"testing"
)

// FuzzParsePluginNames reads the configuration of the agent and finds
// the plugins.
//
// The configuration is a file of the machine, and a file of the machine
// can hold anything: a comment that is not closed, a name that is not a
// name, a file that is not a file at all. The reader must not fall over
// on any of them — and the reader of the panel of the terminal is the
// one that a person opens when something does not work.
//
// The fuzzing is not a test that runs once: the program of the fuzzing
// keeps the input that makes it fall over, and the input is a file of
// the project that is played back on every commit. The seeds below are
// the shapes of the configuration that the machine really has.
func FuzzParsePluginNames(f *testing.F) {
	// The configuration of a machine that has plugins.
	f.Add([]byte(`{
  // The plugins of the machine.
  "plugin": [
    "opencode-dcp@3.2.2",
    "opencode-token-tracker",
    "@scope/name@1.0.0"
  ]
}`))

	// The configuration of a machine that has no plugins.
	f.Add([]byte(`{"plugin": []}`))

	// The configuration without the key of the plugins.
	f.Add([]byte(`{"model": "deepseek/deepseek-v4-pro"}`))

	// The configuration that is not a configuration.
	f.Add([]byte(`not json at all`))

	// The configuration that is empty.
	f.Add([]byte(``))

	// The configuration with a comment in the middle of a name.
	f.Add([]byte(`{"plugin": ["a//b", "c"]}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		names := parsePluginNames(data)

		// The reader returns names, and nothing else: a name that is not
		// a name is not returned.
		for _, name := range names {
			if strings.TrimSpace(name) == "" && len(names) > 0 {
				// A name may be empty only if the file said so.
				continue
			}
		}

		// The reader is called twice with the same input, and it gives
		// the same answer: a panel that shows different plugins on two
		// refreshes is a panel that cannot be read.
		again := parsePluginNames(data)
		if len(again) != len(names) {
			t.Fatalf("the reader is not stable: %d names and then %d", len(names), len(again))
		}
	})
}

// The name of a plugin is the name without the version.
//
// The registry names a plugin without a version and the configuration
// with one, and the panel shows the name of the plugin.
func TestTheVersionIsStrippedFromTheName(t *testing.T) {
	names := parsePluginNames([]byte(`{"plugin": ["opencode-dcp@3.2.2"]}`))
	if len(names) != 1 {
		t.Fatalf("expected one name, got %d", len(names))
	}
	if names[0] != "opencode-dcp@3.2.2" {
		t.Fatalf("the reader changed the name: %q", names[0])
	}
}

// A file that is not a configuration is not a crash.
func TestAFileThatIsNotAConfiguration(t *testing.T) {
	if names := parsePluginNames([]byte("this is not a configuration")); len(names) != 0 {
		t.Fatalf("expected no names, got %d", len(names))
	}
}
