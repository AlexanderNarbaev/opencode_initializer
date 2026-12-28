package executor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"opencode-initializer/core/types"
)

// RunPod is the operator's entrypoint inside the already isolated agent pod.
// Explicit commands get the same prompt as the default harness via the
// environment, without changing their arguments. Ordinary process output
// cannot attest provider usage. Keep raw inputs on the private work volume.
func RunPod(ctx context.Context, request Request, command []string, volume string) (types.Run, error) {
	run := types.Run{ID: AttemptID(request.Task.ID, 1), TaskRef: request.Task.ID, Executor: "k8s", Environment: "cluster", StartedAt: types.Now(), Status: "failed"}
	trace, err := PrepareContext(request, run)
	if err != nil {
		return run, err
	}
	for i := range trace.Steps {
		step := &trace.Steps[i]
		argv := command
		if len(argv) == 0 {
			argv = []string{"dsh", "headless", "--permission-mode", "workspace-write", "--approval-policy", "never", step.Prompt}
		}
		start := time.Now()
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = append(os.Environ(), "AIPDLC_CONTEXT_PROMPT="+step.Prompt)
		var output boundedLog
		cmd.Stdout, cmd.Stderr = &output, &output
		err = cmd.Run()
		run.ExitCode = cmd.ProcessState.ExitCode()
		if output.truncated {
			err = fmt.Errorf("agent output exceeded the evidence size limit")
			run.ExitCode = 126
		}
		fmt.Print(output.buf.String())
		RecordStep(&run, step, start, run.ExitCode, output.buf.String(), len(command) == 0)
		if err != nil {
			trace.Steps = trace.Steps[:i+1]
			break
		}
	}
	run.FinishedAt = types.Now()
	var archiveErr error
	run.ContextDigest, archiveErr = trace.Save(volume)
	if archiveErr != nil {
		return run, archiveErr
	}
	if err == nil {
		err = CheckTrace(volume, run)
	}
	if err == nil {
		run.Status = "succeeded"
	}
	return run, err
}
