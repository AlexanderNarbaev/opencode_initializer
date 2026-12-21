package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// syncRegistry moves the registry of the machine between the machine and
// the cluster.
//
// The memory of the machine is one memory: the lessons that a person
// confirmed on the machine of the person are the lessons of the cluster
// as well, and the lessons of the cluster are the lessons of the
// machine. The two places read the same contracts and speak the same
// protocol, and the memory is the one thing that has to be the same in
// both.
//
// The direction is chosen by the person who runs the command:
//   - pull — the cluster is the source, the machine is written
//   - push — the machine is the source, the cluster is written
//
// What is moved is the lessons and the incidents: the tasks of the
// machine are the tasks of the machine, and the cluster has its own.
func runSync(args []string) int {
	flags := flag.NewFlagSet("sync", flag.ExitOnError)
	direction := flags.String("direction", "pull", "pull or push")
	namespace := flags.String("namespace", "aipdlc", "the namespace of the cluster")
	kubectl := flags.String("kubectl", "", "the program that talks to the cluster")
	context := flags.String("context", "", "the context of the cluster")
	asJSON := flags.Bool("json", false, "print what was moved as JSON")
	verbose := flags.Bool("verbose", false, "name every lesson and every incident that moved")
	flags.Parse(args)

	// The environment of the machine says where the cluster is.
	//
	// The command line of the cluster is the same wherever it is
	// named: the person names it in the environment, and the flag names
	// it for one run. The flag wins over the environment, and the
	// environment wins over the guess.
	if *kubectl == "" {
		*kubectl = os.Getenv("AIPDLC_KUBECTL")
	}
	if *kubectl == "" {
		*kubectl = "kubectl"
	}
	if *namespace == "aipdlc" {
		if fromEnv := os.Getenv("AIPDLC_NAMESPACE"); fromEnv != "" {
			*namespace = fromEnv
		}
	}
	if *context == "" {
		*context = os.Getenv("AIPDLC_KIND_CONTEXT")
	}

	s := openStore()

	// The cluster is asked whether it is there.
	//
	// A machine without a cluster is not a broken machine, and the
	// person has to be told that the memory did not travel — a command
	// that says "nothing was sent" and means "there was nowhere to send
	// it" is a command that lies.
	if !clusterThere(*kubectl, *context) {
		fmt.Fprintf(os.Stderr,
			"aipdlc: the cluster is not there — the memory of the machine did not travel\n")
		return 1
	}

	switch *direction {
	case "pull":
		return syncPull(s, *kubectl, *context, *namespace, *asJSON, *verbose)
	case "push":
		return syncPush(s, *kubectl, *context, *namespace, *asJSON, *verbose)
	default:
		fmt.Fprintf(os.Stderr, "aipdlc: the direction is pull or push, got %q\n", *direction)
		return 2
	}
}

// syncPull writes the registry of the cluster into the machine.
func syncPull(s *store.Store, kubectl, kubeContext, namespace string, asJSON, verbose bool) int {
	lessons, err := readClusterLessons(kubectl, kubeContext, namespace)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the lessons of the cluster cannot be read: %v\n", err)
		return 1
	}
	incidents, err := readClusterIncidents(kubectl, kubeContext, namespace)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the incidents of the cluster cannot be read: %v\n", err)
		return 1
	}

	// The work of the cluster is the work of the machine.
	//
	// The tasks that the cluster did are written into the registry of
	// the machine: the work that was done in the cluster is the work of
	// the machine, and the history of the machine learns from it. A
	// registry that holds the lessons of the cluster and not its work
	// holds the memory of one place and not the memory of the machine.
	clusterTasks, clusterErr := tasksFromCluster()
	if clusterErr != nil {
		clusterTasks = nil
	}

	moved := map[string]any{
		"lessons":   len(lessons),
		"incidents": len(incidents),
		"tasks":     len(clusterTasks),
	}

	// The task of the cluster that is already there is not written twice
	// — its state is written.
	//
	// The machine holds what the task is: its title, its priority, its
	// acceptance, what the agent runs. The cluster holds what came of the
	// work: the phase, the times, the verdict. A task of the machine that
	// is done in the cluster is a task that is done, and the machine has
	// to say so — otherwise the plan shows the work that is already done
	// as the work that is still to do.
	existingTasks, _ := s.Tasks()
	byID := map[string]int{}
	for i := range existingTasks {
		byID[existingTasks[i].ID] = i
	}

	tasksWritten := 0
	tasksUpdated := 0
	changed := false
	for _, task := range clusterTasks {
		if idx, ok := byID[task.ID]; ok {
			other := &existingTasks[idx]
			if other.Status != task.Status ||
				other.StartedAt != task.StartedAt ||
				other.FinishedAt != task.FinishedAt ||
				other.Forecast != task.Forecast {
				other.Status = task.Status
				other.StartedAt = task.StartedAt
				other.FinishedAt = task.FinishedAt
				other.Forecast = task.Forecast
				tasksUpdated++
				changed = true
			}
			continue
		}
		byID[task.ID] = len(existingTasks)
		existingTasks = append(existingTasks, task)
		tasksWritten++
		changed = true
	}
	if changed {
		if err := s.SaveTasks(existingTasks); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the tasks of the cluster cannot be written: %v\n", err)
		}
	}
	moved["tasks_written"] = tasksWritten
	moved["tasks_updated"] = tasksUpdated

	// The work of the cluster teaches the forecast of the machine.
	//
	// The history of the machine is what the forecast is made of, and
	// the work that was done in the cluster is the work of the machine:
	// the time of a task is the time from the start of the run to the
	// end of it, and the task of the cluster says both.
	moved["history_written"] = appendClusterHistory(s, clusterTasks)

	// The lessons of the cluster are written into the registry of the
	// machine — and only those that a person confirmed: a candidate in
	// the cluster is a guess, and a guess does not enter the registry.
	confirmed := make([]types.Lesson, 0, len(lessons))
	for _, lesson := range lessons {
		if lesson.Status.Phase != "approved" {
			continue
		}
		confirmed = append(confirmed, types.Lesson{
			ID:          lesson.ID,
			Title:       lesson.Spec.Title,
			Lesson:      lesson.Spec.Lesson,
			Context:     lesson.Spec.IncidentRef,
			IncidentRef: lesson.Spec.IncidentRef,
			AppliesTo:   lesson.Spec.AppliesTo,
			Checklist:   lesson.Spec.Checklist,
			Rules:       lesson.Spec.Rules,
			Script:      lesson.Spec.Script,
			Status:      "approved",
			ApprovedBy:  lesson.Status.ApprovedBy,
			ApprovedAt:  lesson.Status.ApprovedAt,
			CreatedAt:   lesson.Status.ApprovedAt,
		})
	}
	applied := 0
	if len(confirmed) > 0 {
		if err := s.SaveLessons(confirmed); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the lessons cannot be written: %v\n", err)
			return 1
		}
		applied = applyLessons(s, confirmed)
	}
	moved["lessons_written"] = len(confirmed)
	moved["lessons_applied"] = applied

	// The incidents of the cluster are written into the registry of the
	// machine, and the ones that are already there are not written
	// twice.
	existing := map[string]bool{}
	for _, incident := range mustIncidents(s) {
		existing[incident.ID] = true
	}
	written := 0
	for _, incident := range incidents {
		if existing[incident.ID] {
			continue
		}
		if err := s.AppendIncident(types.Incident{
			ID:         incident.ID,
			Title:      incident.Spec.Title,
			Severity:   incident.Spec.Severity,
			Status:     incident.Status.Phase,
			Source:     incident.Spec.Source,
			Symptom:    incident.Spec.Symptom,
			Analysis:   incident.Spec.Analysis,
			Scenario:   incident.Spec.Scenario,
			DetectedAt: incident.Status.Phase,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the incident cannot be written: %v\n", err)
			return 1
		}
		written++
	}
	moved["incidents_written"] = written

	if asJSON {
		printJSON(moved)
		return 0
	}
	fmt.Printf("pulled from the cluster: %v\n", moved)
	if verbose {
		for _, lesson := range confirmed {
			fmt.Printf("  %-8s %s\n", lesson.ID, lesson.Title)
		}
	}
	return 0
}

// syncPush writes the registry of the machine into the cluster.
func syncPush(s *store.Store, kubectl, kubeContext, namespace string, asJSON, verbose bool) int {
	lessons := mustLessons(s)
	incidents := mustIncidents(s)
	tasks := mustTasks(s)

	moved := map[string]any{"lessons": 0, "incidents": 0, "tasks": 0}

	// The work of the machine goes to the cluster.
	//
	// The person of the machine writes the task on the machine, and the
	// cluster does the work. A task that stays on the machine is a task
	// that nobody does.
	//
	// Only the tasks that the cluster is to do go: the task that says
	// "the work is done on the machine" is not the task of the cluster.
	for _, task := range tasks {
		if task.Executor == "local" {
			continue
		}
		if task.Status == "done" || task.Status == "cancelled" {
			continue
		}
		manifest := taskManifest(task, namespace)
		if err := applyManifest(kubectl, kubeContext, manifest); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the task %s cannot reach the cluster: %v\n", task.ID, err)
			continue
		}
		moved["tasks"] = moved["tasks"].(int) + 1
		if verbose {
			fmt.Printf("  %-8s %s\n", task.ID, task.Title)
		}
	}

	// Only the lessons that a person confirmed go to the cluster: a
	// candidate is a guess, and the cluster has no use for a guess.
	for _, lesson := range lessons {
		if lesson.Status != "approved" {
			continue
		}
		manifest := map[string]any{
			"apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
			"kind":       "Lesson",
			"metadata": map[string]any{
				"name":      strings.ToLower(lesson.ID),
				"namespace": namespace,
				"labels":    map[string]string{"aipdlc/lesson": lesson.ID},
			},
			"spec": map[string]any{
				"title":       lesson.Title,
				"lesson":      lesson.Lesson,
				"incidentRef": lesson.IncidentRef,
				"appliesTo":   lesson.AppliesTo,
				"checklist":   lesson.Checklist,
				"rules":       lesson.Rules,
				// The check that the rule of the lesson names.
				//
				// The rule travels with the check: a rule without a
				// check is a wish, and a wish does not run.
				"script": lesson.Script,
			},
			// The state of the lesson travels with it.
			//
			// A lesson that a person confirmed on the machine is a
			// lesson that a person confirmed everywhere: the cluster
			// has to know who confirmed it, or the lesson of the
			// cluster is a guess — and a guess does not become the
			// registry of the lessons when it comes back.
			"status": map[string]any{
				"phase":      "approved",
				"approvedBy": lesson.ApprovedBy,
				"approvedAt": lesson.ApprovedAt,
			},
		}
		if err := applyManifest(kubectl, kubeContext, manifest); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the lesson %s cannot be written to the cluster: %v\n", lesson.ID, err)
			return 1
		}
		// The state of the lesson is written through the subresource of
		// the status.
		//
		// The status of a thing of the cluster is not a part of the
		// thing: the cluster writes it through the subresource of the
		// status, and the subresource is the only way to write it.
		// A lesson without its state is a lesson that nobody confirmed.
		if err := patchStatus(kubectl, kubeContext, namespace, "lesson",
			strings.ToLower(lesson.ID), map[string]any{
				"phase":      "approved",
				"approvedBy": lesson.ApprovedBy,
				"approvedAt": lesson.ApprovedAt,
			}); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the state of the lesson %s cannot be written: %v\n", lesson.ID, err)
			return 1
		}
		moved["lessons"] = moved["lessons"].(int) + 1
	}

	for _, incident := range incidents {
		manifest := map[string]any{
			"apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
			"kind":       "Incident",
			"metadata": map[string]any{
				"name":      strings.ToLower(incident.ID),
				"namespace": namespace,
				"labels":    map[string]string{"aipdlc/incident": incident.ID},
			},
			"spec": map[string]any{
				"title":    incident.Title,
				"severity": incident.Severity,
				"source":   incident.Source,
				"symptom":  incident.Symptom,
				"analysis": incident.Analysis,
				"scenario": incident.Scenario,
			},
			"status": map[string]any{
				"phase": incident.Status,
			},
		}
		if err := applyManifest(kubectl, kubeContext, manifest); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the incident %s cannot be written to the cluster: %v\n", incident.ID, err)
			return 1
		}
		phase := incident.Status
		if phase == "" {
			phase = "open"
		}
		if err := patchStatus(kubectl, kubeContext, namespace, "incident",
			strings.ToLower(incident.ID), map[string]any{"phase": phase}); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the state of the incident %s cannot be written: %v\n", incident.ID, err)
			return 1
		}
		moved["incidents"] = moved["incidents"].(int) + 1
	}

	if asJSON {
		printJSON(moved)
		return 0
	}
	fmt.Printf("pushed to the cluster: %v\n", moved)
	if verbose {
		for _, lesson := range lessons {
			fmt.Printf("  %-8s %s\n", lesson.ID, lesson.Title)
		}
		for _, incident := range incidents {
			fmt.Printf("  %-8s %s\n", incident.ID, incident.Title)
		}
	}
	return 0
}

// clusterLesson is a lesson of the cluster, in the shape the cluster
// gives it.
type clusterLesson struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Title       string   `json:"title"`
		Lesson      string   `json:"lesson"`
		IncidentRef string   `json:"incidentRef"`
		AppliesTo   []string `json:"appliesTo"`
		Checklist   []string `json:"checklist"`
		Rules       []string `json:"rules"`
		Script      string   `json:"script,omitempty"`
	} `json:"spec"`
	Status clusterLessonStatus `json:"status"`
	ID     string              `json:"id"`
}

// clusterLessonStatus is the state of a lesson of the cluster.
type clusterLessonStatus struct {
	Phase      string `json:"phase"`
	ApprovedBy string `json:"approvedBy"`
	ApprovedAt string `json:"approvedAt"`
}

// clusterIncident is an incident of the cluster.
type clusterIncident struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Title    string `json:"title"`
		Severity string `json:"severity"`
		Source   string `json:"source"`
		Symptom  string `json:"symptom"`
		Analysis string `json:"analysis"`
		Scenario string `json:"scenario"`
	} `json:"spec"`
	Status struct {
		Phase string `json:"phase"`
	} `json:"status"`
	ID string `json:"id"`
}

// readCluster reads the resources of the cluster.
//
// The resources of the cluster are read as they are and are given to
// the caller as the things of the project: the shape of the cluster and
// the shape of the registry are the same thing, and the translation
// happens in one place.
func readCluster(kubectl, kubeContext, namespace, kind string) ([]map[string]any, error) {
	args := []string{}
	if kubeContext != "" {
		args = append(args, "--context", kubeContext)
	}
	args = append(args, "get", kind, "-n", namespace, "-o", "json")

	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("the %s of the cluster cannot be read: %w", kind, err)
	}

	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// applyManifest writes one resource into the cluster.
func applyManifest(kubectl, kubeContext string, manifest map[string]any) error {
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return err
	}

	args := []string{}
	if kubeContext != "" {
		args = append(args, "--context", kubeContext)
	}
	args = append(args, "apply", "-f", "-")

	// The command line of the cluster may be more than one word — the
	// command line of the node of the cluster is "docker exec -i <node>
	// kubectl" — and the words are the words of the command.
	words := strings.Fields(kubectl)
	if len(words) == 0 {
		return fmt.Errorf("there is no command line of the cluster")
	}

	command := exec.Command(words[0], append(words[1:], args...)...)
	command.Stdin = strings.NewReader(string(encoded))
	command.Stderr = os.Stderr
	return command.Run()
}

// printJSON writes a value as JSON.
func printJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		return
	}
	fmt.Println(string(encoded))
}

// writeJSONL writes the records of the registry.
func writeJSONL(path string, rows []map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	handle, err := os.Create(path)
	if err != nil {
		return err
	}
	defer handle.Close()

	writer := bufio.NewWriter(handle)
	for _, row := range rows {
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if _, err := writer.Write(append(encoded, '\n')); err != nil {
			return err
		}
	}
	return writer.Flush()
}

// readClusterLessons reads the lessons of the cluster.
func readClusterLessons(kubectl, kubeContext, namespace string) ([]clusterLesson, error) {
	raw, err := readCluster(kubectl, kubeContext, namespace, "lessons")
	if err != nil {
		return nil, err
	}
	var out []clusterLesson
	for _, item := range raw {
		encoded, err := json.Marshal(item)
		if err != nil {
			continue
		}
		var lesson clusterLesson
		if err := json.Unmarshal(encoded, &lesson); err != nil {
			continue
		}
		if lesson.ID == "" {
			lesson.ID = strings.ToUpper(lesson.Metadata.Name)
		}
		out = append(out, lesson)
	}
	return out, nil
}

// readClusterIncidents reads the incidents of the cluster.
func readClusterIncidents(kubectl, kubeContext, namespace string) ([]clusterIncident, error) {
	raw, err := readCluster(kubectl, kubeContext, namespace, "incidents")
	if err != nil {
		return nil, err
	}
	var out []clusterIncident
	for _, item := range raw {
		encoded, err := json.Marshal(item)
		if err != nil {
			continue
		}
		var incident clusterIncident
		if err := json.Unmarshal(encoded, &incident); err != nil {
			continue
		}
		if incident.ID == "" {
			incident.ID = strings.ToUpper(incident.Metadata.Name)
		}
		out = append(out, incident)
	}
	return out, nil
}

// mustLessons reads the lessons of the machine.
//
// The lessons that wait for a person are read too: the person of the
// machine has to see them, and the cluster does not take them.
// mustTasks reads the tasks of the machine.
//
// The tasks of the machine are the work, and the work is what the
// machine knows about.
func mustTasks(s *store.Store) []types.Task {
	tasks, err := s.Tasks()
	if err != nil {
		return nil
	}
	return tasks
}

func mustLessons(s *store.Store) []types.Lesson {
	lessons, err := s.Lessons()
	if err != nil {
		return nil
	}
	return lessons
}

// mustIncidents reads the incidents of the machine.
func mustIncidents(s *store.Store) []types.Incident {
	incidents, err := s.Incidents()
	if err != nil {
		return nil
	}
	return incidents
}

// patchStatus writes the state of a thing of the cluster.
//
// The state is written through the subresource of the status, and not
// as a part of the thing: the cluster holds the state apart from the
// thing, and the subresource is the way into it.
func patchStatus(kubectl, kubeContext, namespace, kind, name string, status map[string]any) error {
	payload, err := json.Marshal(map[string]any{"status": status})
	if err != nil {
		return err
	}

	args := []string{}
	if kubeContext != "" {
		args = append(args, "--context", kubeContext)
	}
	args = append(args, "patch", kind, name, "-n", namespace,
		"--subresource=status", "--type=merge", "-p", string(payload))

	command := exec.Command(kubectl, args...)
	command.Stderr = os.Stderr
	return command.Run()
}

// applyLessons applies the lessons that came from the cluster.
//
// The lesson that came from the cluster is a lesson that a person
// confirmed there, and it is applied here as it is applied there: the
// checklist of the machine grows, and the rule of the lesson is written
// down.
//
// A lesson that is applied twice is applied once: the machine does not
// grow two copies of the same rule because the memory was moved twice.
func applyLessons(s *store.Store, lessons []types.Lesson) int {
	checklist, err := s.Checklist("default")
	if err != nil {
		checklist = types.Checklist{Name: "default"}
	}

	existing := map[string]bool{}
	for _, item := range checklist.Items {
		existing[item] = true
	}

	rules, _ := s.Rules()
	knownRules := map[string]bool{}
	for _, rule := range rules {
		knownRules[rule.LessonRef+"|"+rule.Text] = true
	}

	applied := 0
	for _, lesson := range lessons {
		touched := false

		for _, item := range lesson.Checklist {
			if existing[item] {
				continue
			}
			checklist.Items = append(checklist.Items, item)
			existing[item] = true
			touched = true
		}

		for _, text := range lesson.Rules {
			key := lesson.ID + "|" + text
			if knownRules[key] {
				continue
			}
			knownRules[key] = true
			if err := s.AppendRule(types.Rule{
				ID:        fmt.Sprintf("RULE-%s", lesson.ID),
				Text:      text,
				LessonRef: lesson.ID,
				AppliesTo: lesson.AppliesTo,
				Script:    lesson.Script,
				CreatedAt: types.Now(),
			}); err != nil {
				continue
			}
			touched = true
		}

		if !touched {
			continue
		}
		applied++
	}

	if len(checklist.Items) > 0 {
		checklist.Version++
		if err := s.SaveChecklist(checklist); err != nil {
			return applied
		}
	}
	return applied
}

// clusterThere asks the cluster whether it is there.
//
// The question is cheap and it is asked before anything is written: a
// cluster that is not there is said, and the memory of the machine
// stays where it is.
func clusterThere(kubectl, kubeContext string) bool {
	// The command line of the cluster may be more than one word — the
	// command line of the node of the cluster is "docker exec -i <node>
	// kubectl" — and the words are the words of the command.
	words := strings.Fields(kubectl)
	if len(words) == 0 {
		return false
	}
	kubectl = words[0]

	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath(kubectl); lookErr == nil {
			kubectl = found
		} else {
			// The command line of the cluster is a program of the
			// machine, and the machine keeps it in the place where it
			// keeps its programs.
			for _, candidate := range []string{
				filepath.Join(os.Getenv("HOME"), ".local", "bin", "kubectl"),
				"/usr/local/bin/kubectl",
				"/usr/bin/kubectl",
			} {
				if _, err := os.Stat(candidate); err == nil {
					kubectl = candidate
					break
				}
			}
		}
	}
	if _, err := os.Stat(kubectl); err != nil {
		return false
	}

	args := []string{}
	if kubeContext != "" {
		args = append(args, "--context", kubeContext)
	}
	args = append(args, "get", "namespace")

	command := exec.Command(words[0], append(words[1:], args...)...)
	return command.Run() == nil
}

// taskManifest makes the manifest of the task for the cluster.
//
// The manifest is the task of the contract, and the cluster reads the
// same words that the machine reads. The name of the task is a name
// that the cluster can hold: the name of the task of the machine is
// written in the labels, and the name of the resource is the name
// without the characters that a name of a resource may not hold.
func taskManifest(task types.Task, namespace string) map[string]any {
	name := strings.ToLower(task.ID)
	name = strings.ReplaceAll(name, "_", "-")

	spec := map[string]any{
		"title":       task.Title,
		"description": task.Description,
		"priority":    task.Priority,
		"acceptance":  task.Acceptance,
		"labels":      task.Labels,
		"artifacts":   task.Artifacts,
		"executor":    "k8s",
		// What the agent of the task runs, and the artifacts it leaves.
		"command": task.Command,
	}
	if task.Owner != "" {
		spec["owner"] = task.Owner
	}
	if len(task.DependsOn) > 0 {
		spec["dependsOn"] = task.DependsOn
	}
	if len(task.Checks) > 0 {
		spec["checks"] = task.Checks
	}

	return map[string]any{
		"apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
		"kind":       "Task",
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
			"labels":    map[string]string{"aipdlc/task": task.ID},
		},
		"spec": spec,
	}
}

// appendClusterHistory writes the work of the cluster into the history of
// the machine.
//
// The history of the machine is what the forecast is made of, and the
// work that was done in the cluster is the work of the machine: the time
// of a task is the time from the start of the run to the end of it, and
// the task of the cluster says both.
//
// A run that already taught the forecast is not taught to it again — the
// history of the machine would grow on every reading of the cluster, and
// the forecast would grow heavier with the work that was counted before.
func appendClusterHistory(s *store.Store, tasks []types.Task) int {
	history, _ := s.History()
	knownRuns := map[string]bool{}
	for _, entry := range history {
		knownRuns[entry.TaskRef+"@"+entry.When()] = true
	}

	written := 0
	for _, task := range tasks {
		if task.StartedAt == "" || task.FinishedAt == "" {
			continue
		}
		started, startErr := time.Parse(time.RFC3339, task.StartedAt)
		finished, finishErr := time.Parse(time.RFC3339, task.FinishedAt)
		if startErr != nil || finishErr != nil {
			continue
		}
		seconds := int(finished.Sub(started).Seconds())
		if seconds <= 0 {
			continue
		}
		key := task.ID + "@" + task.FinishedAt
		if knownRuns[key] {
			continue
		}
		knownRuns[key] = true
		if err := s.AppendHistory(types.HistoryEntry{
			TaskRef:    task.ID,
			Labels:     task.Labels,
			Seconds:    seconds,
			ExecutedAt: task.FinishedAt,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the history of the cluster cannot be written: %v\n", err)
			continue
		}
		written++
	}
	return written
}
