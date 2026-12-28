package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

type junitCounts struct {
	Tests    int `json:"tests,omitempty"`
	Failures int `json:"failures,omitempty"`
	Errors   int `json:"errors,omitempty"`
	Skipped  int `json:"skipped,omitempty"`
}

// Recount real test cases. Summary counters alone cannot establish success.
// Logs, failure messages, class names and environment properties stay local.
func readJUnit(raw []byte) (junitCounts, error) {
	type frame struct {
		name  string
		attr  map[string]string
		start junitCounts
	}
	var counts junitCounts
	var stack []frame
	invalid := errors.New("unsupported, empty or inconsistent JUnit XML")
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	root := false
	for {
		token, err := decoder.Token()
		if err == io.EOF && counts.Tests > 0 && len(stack) == 0 {
			return counts, nil
		}
		if err != nil {
			return counts, invalid
		}
		var parent frame
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		switch item := token.(type) {
		case xml.StartElement:
			name := item.Name.Local
			if item.Name.Space != "" || len(stack) > 32 || len(stack) == 0 && root {
				return counts, invalid
			}
			root = true
			attrs := map[string]string{}
			for _, attr := range item.Attr {
				if _, dup := attrs[attr.Name.Local]; dup || attr.Name.Space != "" {
					return counts, invalid
				}
				if (name == "testcase" || name == "testsuite" || name == "testsuites") &&
					!junitAttribute(name, attr.Name.Local, attr.Value) {
					return counts, invalid
				}
				attrs[attr.Name.Local] = attr.Value
			}
			stack = append(stack, frame{name, attrs, counts})
			suite := parent.name == "testsuite" || parent.name == "testsuites"
			switch {
			case name == "testsuites" && parent.name == "":
			case name == "testsuite" && (parent.name == "" || suite):
			case name == "testcase" && parent.name == "testsuite":
				if strings.TrimSpace(attrs["name"]) == "" {
					return counts, invalid
				}
				counts.Tests++
			case (name == "failure" || name == "error" || name == "skipped") && parent.name == "testcase":
				if counts.Failures != parent.start.Failures || counts.Errors != parent.start.Errors || counts.Skipped != parent.start.Skipped {
					return counts, invalid
				}
				switch name {
				case "failure":
					counts.Failures++
				case "error":
					counts.Errors++
				case "skipped":
					counts.Skipped++
				}
			case (name == "system-out" || name == "system-err" || name == "properties") && (suite || parent.name == "testcase"):
			case name == "property" && parent.name == "properties":
			default:
				return counts, invalid
			}
		case xml.EndElement:
			if parent.name == "testsuite" || parent.name == "testsuites" {
				totals := map[string]int{"tests": counts.Tests - parent.start.Tests, "errors": counts.Errors - parent.start.Errors,
					"skipped": counts.Skipped - parent.start.Skipped, "failures": counts.Failures - parent.start.Failures, "disabled": 0}
				for k, n := range totals {
					if reported, ok := parent.attr[k]; ok && reported != strconv.Itoa(n) {
						return counts, invalid
					}
				}
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			switch parent.name {
			case "failure", "error", "skipped", "system-out", "system-err", "property":
			default:
				if len(bytes.TrimSpace(item)) != 0 {
					return counts, invalid
				}
			}
		case xml.Comment:
		case xml.ProcInst:
			if root || item.Target != "xml" {
				return counts, invalid
			}
		default:
			return counts, invalid
		}
	}
}

// A vendor-specific outcome attribute can contradict the child elements.
// Only accept metadata and the counters checked against those elements.
func junitAttribute(element, key, value string) bool {
	switch key {
	case "name", "id", "time", "timestamp", "classname", "file", "line", "assertions",
		"hostname", "package", "type_param", "value_param":
		return true
	case "tests", "failures", "errors", "skipped", "disabled":
		return element != "testcase"
	case "status":
		return element == "testcase" && value == "run"
	case "result":
		return element == "testcase" && value == "completed"
	}
	return false
}
