// Package model is the one boundary before the model.
//
// The rest of the system must not know which model answers. The way it
// asks a question, the way it reads an answer and the way it judges the
// answer must be replaceable, and the replacement must not be a rewrite
// of the system.
//
// Everything that touches a model goes through here:
//
//   - the **choice** — which model answers, and why;
//   - the **route** — the provider and the key that go to the agent;
//   - the **price** — what the model costs, so that the outcome of the
//     work can be measured.
//
// The core of the system does not name a model. A task runs with two
// different models without a change of the code, and the verdict of the
// two is comparable — that is the proof that the boundary is a
// boundary.
package model

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Choice is which model answers, and why.
//
// The choice is a fact of the work, and it is written down with the
// attempt: the cost and the quality of the work are read out of it, and
// a system that cannot say which model did the work cannot compare two
// ways of doing it.
type Choice struct {
	// Model is the model that answers: "provider/model".
	Model string `json:"model"`

	// Provider is the provider the model belongs to.
	Provider string `json:"provider,omitempty"`

	// Route is the name of the route the agent runs by.
	//
	// The route names the key of the provider, and only that key goes
	// to the agent.
	Route string `json:"route,omitempty"`

	// Reason is why this model and not another one.
	Reason string `json:"reason,omitempty"`

	// CostPer1k is what the model costs for a thousand tokens.
	CostPer1k float64 `json:"cost_per_1k,omitempty"`

	// Currency is the money the cost is in.
	Currency string `json:"currency,omitempty"`
}

// Registry is the file of the models of the machine.
//
// The registry is a data file of the project: the person of the machine
// writes it, and the system reads it.
const Registry = "src/data/providers.json"

// routingPath is the file of the routes of the machine.
const routingPath = "src/data/routing.json"

// Pick chooses the model for the work.
//
// The choice is by the complexity of the work: the rules of the
// complexity are in the routing of the machine, and the routing says
// which model answers which kind of work.
//
// The choice is not made by the model and not by the opinion of the
// person: it is read out of the registry, and the registry is a data
// file that the person of the machine writes.
func Pick(root, kind string, complexity string) (Choice, error) {
	routing, err := readRouting(root)
	if err != nil {
		return Choice{}, err
	}
	if routing == nil {
		return Choice{}, fmt.Errorf("the routing of the machine is not here")
	}

	// The kind of the work names the route.
	routes, _ := routing["task_routing"].(map[string]any)
	entry, found := routes[kind]
	if !found {
		return Choice{}, fmt.Errorf("the kind of the work is not in the routing: %s", kind)
	}

	// The complexity of the work chooses between the rules.
	if complexity != "" {
		rules, _ := routing["complexity_rules"].(map[string]any)
		if rule, ok := rules[complexity].(map[string]any); ok {
			if model, ok := rule["model"].(string); ok {
				entry = rule
				_ = model
			}
		}
	}

	fields, _ := entry.(map[string]any)
	choice := Choice{
		Model:    stringOf(fields, "model"),
		Provider: stringOf(fields, "provider"),
	}
	if choice.Model == "" {
		return Choice{}, fmt.Errorf("the route of the work names no model")
	}
	if choice.Provider == "" {
		if index := strings.Index(choice.Model, "/"); index > 0 {
			choice.Provider = choice.Model[:index]
		}
	}
	choice.Route = choice.Provider

	// The price of the model is the price of the provider.
	choice.CostPer1k, choice.Currency = PriceOf(root, choice.Provider)
	return choice, nil
}

// Default says the model of the machine by default.
//
// The default is the route of the registry, and the registry says which
// route the machine takes when nobody said.
func Default(root string) (Choice, error) {
	routing, err := readRouting(root)
	if err != nil {
		return Choice{}, err
	}
	if routing == nil {
		return Choice{}, fmt.Errorf("the routing of the machine is not here")
	}

	defaults, _ := routing["defaults"].(map[string]any)
	provider := stringOf(defaults, "default_provider")
	if provider == "" {
		return Choice{}, fmt.Errorf("the registry of the machine names no default route")
	}

	choice := Choice{Provider: provider, Route: provider}
	choice.CostPer1k, choice.Currency = PriceOf(root, provider)
	return choice, nil
}

// PriceOf says what the provider costs for a thousand tokens.
//
// The price of a prepaid plan is zero: the work is paid for in
// advance, and a token of a prepaid plan is not a token that is paid
// for by the token.
//
// This is the only place where the registry of the providers is read:
// the price of the work must be one fact, and not two facts that
// disagree.
func PriceOf(root, provider string) (float64, string) {
	raw, err := os.ReadFile(filepath.Join(root, Registry))
	if err != nil {
		return 0, ""
	}
	var registry map[string]any
	if err := json.Unmarshal(stripComments(string(raw)), &registry); err != nil {
		return 0, ""
	}

	for _, part := range []string{"providers", "token_plans"} {
		entries, _ := registry[part].(map[string]any)
		entry, found := entries[provider]
		if !found {
			continue
		}
		fields, _ := entry.(map[string]any)
		switch price := fields["cost_per_1k"].(type) {
		case float64:
			return price, "USD"
		case int:
			return float64(price), "USD"
		}
	}
	return 0, ""
}

// readRouting reads the routing of the machine.
func readRouting(root string) (map[string]any, error) {
	raw, err := os.ReadFile(filepath.Join(root, routingPath))
	if err != nil {
		return nil, err
	}
	var routing map[string]any
	if err := json.Unmarshal(stripComments(string(raw)), &routing); err != nil {
		return nil, err
	}
	return routing, nil
}

// stringOf reads a string of the map.
func stringOf(fields map[string]any, name string) string {
	if fields == nil {
		return ""
	}
	value, _ := fields[name].(string)
	return value
}

// stripComments takes the comments of the JSON away.
//
// The registries of the machine are written for the person to read, and
// the person writes comments in them.
func stripComments(raw string) []byte {
	var out strings.Builder
	inString := false
	escaped := false

	for i := 0; i < len(raw); i++ {
		char := raw[i]

		if inString {
			out.WriteByte(char)
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				inString = false
			}
			continue
		}

		if char == '"' {
			inString = true
			out.WriteByte(char)
			continue
		}

		// The comment runs to the end of the line.
		//
		// A comment is a "//" that is not inside a string and not the
		// "//" of an address: the registries carry addresses, and the
		// address is not a comment.
		if char == '/' && i+1 < len(raw) && raw[i+1] == '/' {
			before := byte(' ')
			if i > 0 {
				before = raw[i-1]
			}
			if before != ':' {
				for i < len(raw) && raw[i] != '\n' {
					i++
				}
				out.WriteByte('\n')
				continue
			}
		}

		out.WriteByte(char)
	}
	return []byte(out.String())
}
