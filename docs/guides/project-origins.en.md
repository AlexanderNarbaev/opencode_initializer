# From a setup script to a verified result

The starting point was a developer setting up Java, frontend tools, Docker and OpenCode on WSL. Installing each component by hand took time. Running setup again had to respect existing project choices. That remains a practical measure of a successful installation.

## What shaped the project

| Experience | Design response | Check today |
|---|---|---|
| OpenCode could fail to start after installation because the configuration shape had changed | Separate the configuration template from runtime checks | Run `bash dev.sh stack check`, then `bash setup.sh --health` |
| A repeated install could change project settings | Track completed steps, separate scaffolding from machine setup and isolate npm settings in tests | Review the log and Git changes, then compare ignored files separately |
| The same command depended on networking, proxies and privileges on WSL and native Linux | Inspect the environment before connecting services | Compare diagnostic output, logs and the selected profile |
| An available agent gave no evidence that the task was delivered | Store criteria, attempts, evidence and human decisions in the project | [Run an offline cycle](aipdlc-usage.en.md) |

The [initial public release](https://github.com/AlexanderNarbaev/opencode_initializer/commit/9c853aa4) focused on machine setup. Later work added [Linux improvements](https://github.com/AlexanderNarbaev/opencode_initializer/commit/5d543d0f), [the AIPDLC design](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e8e1442a) and [OpenCode configuration recovery](https://github.com/AlexanderNarbaev/opencode_initializer/commit/f313b5d1). You can use the installer and the engineering cycle independently.

## Limits of the evidence

An unavailable provider, an unknown price and a failed check need different responses. Compare routes on the same task snapshot, record elapsed time and keep automated checks separate from human acceptance. The external W8 study tested code comprehension. It did not measure the cost of taking a fix through release. See the [W8 criteria](../requirements/aipdlc-w8.en.md) for the readiness policy.

During recovery, back up project files and work history separately. Regenerating configuration does not recover chat history or an application database. Check that you can read the backup before changing an existing environment.
