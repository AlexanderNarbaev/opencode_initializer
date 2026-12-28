package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"opencode-initializer/core/types"
)

// runStatus says what the state of the machine is.
//
// The command is one place where the person of the machine sees
// everything: the work that is going to be done, the lessons that were
// confirmed, the candidates that wait for a person, the incidents that
// are open, and the rules the machine works by.
//
// The command reads the registry and it does not change it: the state
// is read, and a reading that changes what it reads is not a reading.
func runStatus(args []string) int {
	flags := flag.NewFlagSet("status", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the state as JSON")
	flags.Parse(args)

	s := openStore()

	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the work cannot be read: %v\n", err)
		return 1
	}
	lessons, err := s.Lessons()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the lessons cannot be read: %v\n", err)
		return 1
	}
	incidents, err := s.Incidents()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the incidents cannot be read: %v\n", err)
		return 1
	}
	rules, err := s.Rules()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rules cannot be read: %v\n", err)
		return 1
	}
	checklist, err := s.Checklist("default")
	if err != nil && !os.IsNotExist(err) {
		return failCycle(err)
	}
	if err != nil {
		checklist = types.Checklist{Name: "default"}
	}

	// The work is counted by its state.
	byState := map[string]int{}
	for _, task := range tasks {
		state := task.Status
		if state == "" {
			state = "unknown"
		}
		byState[state]++
	}

	// The candidates are the lessons that wait for a person, and the
	// candidates are in the file of the candidates — and the lessons
	// are in the file of the lessons.
	candidates, err := s.Candidates()
	if err != nil {
		return failCycle(err)
	}

	confirmed := 0
	for _, lesson := range lessons {
		if lesson.Status == "approved" {
			confirmed++
		}
	}

	openIncidents := 0
	for _, incident := range incidents {
		if incident.Status != "resolved" {
			openIncidents++
		}
	}

	mode := "standalone"
	if os.Getenv("PGSERVICE") != "" && os.Getenv("ISOLATED_CIRCUIT") != "true" {
		mode = "team-configured"
	}
	var disabled = []string{}
	if reg, e := readSources(s.Root); e == nil {
		for _, source := range reg.Sources {
			if !source.Enabled {
				disabled = append(disabled, source.ID)
			}
		}
	} else if !os.IsNotExist(e) {
		return failCycle(e)
	} else {
		disabled = append(disabled, "external sources")
	}
	state := map[string]any{
		"mode": mode, "registry": "local working copy", "disabled_sources": disabled,
		"tasks":             len(tasks),
		"tasks_by_state":    byState,
		"lessons":           len(lessons),
		"lessons_confirmed": confirmed,
		"candidates":        len(candidates),
		"incidents":         len(incidents),
		"incidents_open":    openIncidents,
		"rules":             len(rules),
		"checklist":         len(checklist.Items),
	}

	if *asJSON {
		printJSON(state)
		return 0
	}

	fmt.Printf("AIPDLC %s. Local registry. Disabled sources %v\n", mode, disabled)
	fmt.Printf("  the work        %d task(s)\n", len(tasks))
	if len(tasks) > 0 {
		states := make([]string, 0, len(byState))
		for name := range byState {
			states = append(states, name)
		}
		sortStrings(states)
		parts := make([]string, 0, len(states))
		for _, name := range states {
			parts = append(parts, fmt.Sprintf("%s %d", name, byState[name]))
		}
		fmt.Printf("                 %s\n", strings.Join(parts, ", "))
	}
	fmt.Printf("  the lessons     %d confirmed, %d waiting for a person\n", confirmed, len(candidates))
	fmt.Printf("  the incidents   %d, %d open\n", len(incidents), openIncidents)
	fmt.Printf("  the rules       %d rule(s), %d item(s) of the checklist\n", len(rules), len(checklist.Items))

	// The last run of the machine.
	//
	// The person has to see that the machine works: the last run, when
	// it was and how long it took. A machine that has never run and a
	// machine that ran an hour ago are different machines, and the state
	// of the machine says which one it is.
	history, err := forecastHistory(s)
	if err == nil && len(history) > 0 {
		last := history[len(history)-1]
		fmt.Printf("  the last run   %s, %dm %ds\n",
			last.When(), last.Seconds/60, last.Seconds%60)
	}

	// The work is counted by what it left behind.
	//
	// The artifacts are the files that the work left, and they are the
	// proof of the work. The person has to see how many of the promised
	// files are there — and a task that promised files and left none is
	// a task whose acceptance was not met.
	var promised, left int
	for _, task := range tasks {
		if len(task.Artifacts) == 0 {
			continue
		}
		promised += len(task.Artifacts)
		for _, artifact := range task.Artifacts {
			if _, err := os.Stat(filepath.Join(s.Root, artifact)); err == nil {
				left++
			}
		}
	}
	if promised > 0 {
		fmt.Printf("  the artifacts  %d of %d promised file(s) are there\n", left, promised)
	}

	// The work is counted by the place it came from.
	//
	// The person has to see where the work comes from: the work that
	// the person wrote down and the work that came from a source are
	// not the same work, and the machine treats them differently.
	byOrigin := map[string]int{}
	for _, task := range tasks {
		origin := "the person of the machine"
		for _, label := range task.Labels {
			if strings.HasPrefix(label, "TS-") {
				origin = label
				break
			}
		}
		byOrigin[origin]++
	}
	if len(byOrigin) > 0 {
		names := make([]string, 0, len(byOrigin))
		for name := range byOrigin {
			names = append(names, name)
		}
		sortStrings(names)
		parts := make([]string, 0, len(names))
		for _, name := range names {
			parts = append(parts, fmt.Sprintf("%s %d", name, byOrigin[name]))
		}
		fmt.Printf("  the origin     %s\n", strings.Join(parts, ", "))
	}

	// The cluster is asked about itself.
	//
	// The machine has one memory and two places, and the person has to
	// see both: the work of the machine of the person and the work of
	// the cluster. The cluster that is not there is said and is not an
	// error — a person who works without a cluster is not broken.
	if cluster, ok := clusterState(); ok {
		fmt.Printf("  the cluster    %s\n", cluster)
	}

	// The lessons of the cluster are asked about too.
	//
	// The memory is one memory, and the cluster holds a part of it: the
	// lessons that a person confirmed in the cluster are the lessons of
	// the machine, and the person has to see them.
	// The memory of the cluster is asked about too.
	//
	// The memory is one memory, and the person has to see both of the
	// places that hold it — otherwise the person does not know whether
	// the lesson they confirmed is in the cluster or only here.
	if lessons, confirmed, ok := clusterLessons(); ok {
		fmt.Printf("  the cluster   %d lesson(s) there, %d confirmed there\n", lessons, confirmed)
	}
	if incidents, ok := clusterIncidentCount(); ok {
		fmt.Printf("  the memory    %d incident(s) in the cluster\n", incidents)
	}
	if forecast, waiting, ok := clusterForecast(); ok {
		fmt.Printf("  the forecast  %s of work waiting in the cluster\n", forecast)
		_ = waiting
	}

	if len(candidates) > 0 {
		fmt.Println()
		fmt.Println("The lessons that wait for a person:")
		for _, candidate := range candidates {
			fmt.Printf("  %-8s %s\n", candidate.ID, candidate.Title)
		}
		fmt.Println("  Confirm one with: aipdlc lesson approve <ID> --by <person>")
	}

	// The incidents that wait for a reading.
	//
	// An incident that is not resolved is something that went wrong and
	// that nobody has read yet. The person has to see it: an incident
	// that waits in a file is an incident that nobody knows about.
	var waiting []types.Incident
	for _, incident := range incidents {
		if incident.Status != "resolved" {
			waiting = append(waiting, incident)
		}
	}
	if len(waiting) > 0 {
		fmt.Println()
		fmt.Println("The things that went wrong and that nobody has read yet:")
		for _, incident := range waiting {
			fmt.Printf("  %-8s [%s] %s\n", incident.ID, incident.Severity, incident.Title)
		}
		fmt.Println("  Read one with: aipdlc incident show <ID>")
	}

	return 0
}

// sortStrings sorts the names in place.
//
// The names are the states of the work, and the person reads them in
// the same order every time.
func sortStrings(names []string) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

// ensure the encoding is used — the state may be printed as JSON.
var _ = json.Marshal

// clusterState asks the cluster about the work that is in it.
//
// The cluster is asked with the plain client of the cluster, and the
// answer is one line: the tasks and their phases. The cluster that is
// not there is not a failure of the machine — a person who works
// without a cluster is not broken, and the machine says that the
// cluster is not there.
func clusterState() (string, bool) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath("kubectl"); lookErr == nil {
			kubectl = found
		} else {
			return "", false
		}
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	// The answer of the cluster is read as JSON, and the phases are
	// counted here.
	//
	// The path of the answer asks for one thing at a time: the answer
	// of the cluster is a list of tasks, and the list is read whole.
	args := []string{"get", "tasks", "-n", namespace, "-o", "json"}
	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return "", false
	}

	var list struct {
		Items []struct {
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return "", false
	}
	if len(list.Items) == 0 {
		return "no task(s)", true
	}

	counts := map[string]int{}
	for _, item := range list.Items {
		phase := item.Status.Phase
		if phase == "" {
			phase = "unknown"
		}
		counts[phase]++
	}

	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sortStrings(names)

	parts := make([]string, 0, len(names))
	total := 0
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%s %d", name, counts[name]))
		total += counts[name]
	}
	return fmt.Sprintf("%d task(s) — %s", total, strings.Join(parts, ", ")), true
}

// clusterMemory asks the cluster about the memory that it holds.
//
// The lessons and the incidents of the cluster are the same things that
// the machine holds, and the cluster that is not there is not an error.
// clusterIncidentCount asks the cluster about the incidents it holds.
//
// The incidents are the things that went wrong, and the cluster holds
// the ones that went wrong there. The cluster that is not there is not
// a failure: the machine says what it holds and says nothing about the
// cluster.
func clusterIncidentCount() (int, bool) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath("kubectl"); lookErr == nil {
			kubectl = found
		} else {
			return 0, false
		}
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	incidents, ok := clusterCount(kubectl, namespace, "incidents")
	if !ok {
		return 0, false
	}
	return incidents, true
}

// clusterCount counts the resources of the cluster.
func clusterCount(kubectl, namespace, kind string) (int, bool) {
	args := []string{"get", kind, "-n", namespace, "-o", "json"}
	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return 0, false
	}

	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return 0, false
	}
	return len(list.Items), true
}

// clusterLessons asks the cluster about the lessons it holds.
//
// The lessons of the cluster are read through the plain client of the
// cluster. The cluster that is not there is not a failure: the machine
// says what it holds and says nothing about the cluster.
// clusterLessons asks the cluster about the lessons it holds.
//
// The lessons are the ones that a person confirmed, and the cluster
// holds the ones they confirmed there. The cluster that is not there is
// not a failure: the machine says what it holds and says nothing about
// the cluster.
func clusterLessons() (int, int, bool) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath(kubectl); lookErr == nil {
			kubectl = found
		} else {
			return 0, 0, false
		}
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	args := []string{"get", "lessons", "-n", namespace, "-o", "json"}
	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return 0, 0, false
	}

	var list struct {
		Items []struct {
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return 0, 0, false
	}

	confirmed := 0
	for _, item := range list.Items {
		if item.Status.Phase == "approved" {
			confirmed++
		}
	}
	return len(list.Items), confirmed, true
}

// clusterForecast says how much work the cluster has in front of it.
//
// The forecast of every task of the cluster is what the history of the
// cluster says about it, and the sum of the forecasts of the tasks that
// are not done is the work that is waiting. A cluster whose history says
// nothing says nothing, and the person sees that instead of a number
// that was made up.
func clusterForecast() (string, int, bool) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath(kubectl); lookErr == nil {
			kubectl = found
		} else {
			return "", 0, false
		}
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	args := []string{"get", "tasks", "-n", namespace, "-o", "json"}
	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return "", 0, false
	}

	var list struct {
		Items []struct {
			Status struct {
				Phase           string `json:"phase"`
				ForecastSeconds int    `json:"forecastSeconds"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return "", 0, false
	}

	total := 0
	waiting := 0
	for _, item := range list.Items {
		if item.Status.Phase == "done" || item.Status.Phase == "failed" {
			continue
		}
		waiting++
		total += item.Status.ForecastSeconds
	}
	if waiting == 0 {
		return "nothing", 0, true
	}
	if total == 0 {
		return "an unknown amount of", waiting, true
	}
	return fmt.Sprintf("%dm %ds of", total/60, total%60), waiting, true
}
