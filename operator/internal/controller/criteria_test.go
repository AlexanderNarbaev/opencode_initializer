package controller

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"

	"opencode-initializer/operator/api/v1alpha1"
)

func TestCriteriaReachAgentAndVerifier(t *testing.T) {
	const criteria = `[{"id":"AC-1","text":"First line\n\"quoted\"","check":"scripts/check.sh","expected":"$(AIPDLC_TASK_ID)","required":true,"status":"pending","evidence_refs":["EV-1"]}]`
	task := &v1alpha1.Task{ObjectMeta: metaObjectMeta("test")}
	if err := json.Unmarshal([]byte(criteria), &task.Spec.Criteria); err != nil {
		t.Fatal(err)
	}
	copy := task.DeepCopy()
	copy.Spec.Criteria[0].Text = "edited"
	copy.Spec.Criteria[0].EvidenceRefs[0] = "EV-edited"
	if task.Spec.Criteria[0].Text == "edited" || task.Spec.Criteria[0].EvidenceRefs[0] != "EV-1" {
		t.Error("task copy shares criterion data")
	}
	var expected []map[string]any
	if err := json.Unmarshal([]byte(criteria), &expected); err != nil {
		t.Fatal(err)
	}
	r := TaskReconciler{Namespace: "aipdlc"}
	ctx := context.Background()
	for _, job := range []*batchv1.Job{r.jobFor(ctx, task), r.verdictJobFor(ctx, task)} {
		var values []string
		for _, env := range job.Spec.Template.Spec.Containers[0].Env {
			if env.Name == "AIPDLC_TASK_CRITERIA" {
				values = append(values, env.Value)
			}
		}
		if len(values) != 1 || strings.Contains(values[0], "$(") {
			t.Errorf("job %s: missing, duplicated or expandable criteria %q", job.Name, values)
			continue
		}
		var got []map[string]any
		if err := json.Unmarshal([]byte(values[0]), &got); err != nil || !reflect.DeepEqual(got, expected) {
			t.Errorf("job %s: altered criteria %s", job.Name, values[0])
		}
	}
}

func TestTaskCRDPreservesCriterionFields(t *testing.T) {
	raw, err := os.ReadFile("../../config/crd/aipdlc.opencode-initializer.dev_tasks.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var crd unstructured.Unstructured
	if err := yaml.NewYAMLToJSONDecoder(strings.NewReader(string(raw))).Decode(&crd); err != nil {
		t.Fatal(err)
	}
	versions, ok, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	if err != nil || !ok || len(versions) == 0 {
		t.Fatalf("no CRD version: %v", err)
	}
	item, ok, err := unstructured.NestedMap(versions[0].(map[string]any), "schema", "openAPIV3Schema",
		"properties", "spec", "properties", "criteria", "items")
	if err != nil || !ok {
		t.Fatalf("no criteria schema: %v", err)
	}
	required, _, _ := unstructured.NestedStringSlice(item, "required")
	if !reflect.DeepEqual(required, []string{"id", "text", "check", "expected"}) {
		t.Errorf("incorrect required fields: %v", required)
	}
	for name, want := range map[string]string{
		"id": "string", "text": "string", "check": "string", "expected": "string",
		"required": "boolean", "status": "string", "evidence_refs": "array",
	} {
		got, _, _ := unstructured.NestedString(item, "properties", name, "type")
		if got != want {
			t.Errorf("field %s: got %q, want %q", name, got, want)
		}
	}
}
