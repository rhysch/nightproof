# NightProof

NightProof checks Go README instructions overnight and delivers a tested patch for outdated package paths.

## Demo

[Watch or download the 73-second demo video](demo/NightProof.mp4).

## Start

Install [Go 1.22+](https://go.dev/dl/). Node.js 22.18+ and npm enable the Omega agent workflow. Without Node, NightProof starts in Go-only mode. No API key is needed.

| System | Start |
|---|---|
| Windows | Double-click `Start.cmd` |
| macOS | Double-click `Start.command`, or run `bash start.sh` in Terminal |
| Linux or WSL | Run `bash start.sh` in Terminal |

Keep the terminal open. Open the printed `http://localhost:PORT` address in your browser. In WSL use the exact URL printed by NightProof. The port changes each time.

## Try it

1. Click **Test recovery**. Wait for **Interrupted**.
2. Click **Resume**. The inspector's results survive the interruption.
3. Open the verified build command and download the patch. The sample has one passing test, one verified correction and one skipped pipeline.

[Watch the 73-second demo](demo/NightProof.mp4) · [View the log](demo/events.jsonl) · [Review the patch](demo/README.patch)

The first launch downloads Omega and may take a few minutes. No API key is needed. With only Go and Git, `go run .` runs a local fallback if Omega is unavailable. The fallback stops at a checkpoint without killing a worker. Use Omega for the real recovery test.

## Check your own project

Only use trusted Go repositories. Tests execute local code with your user permissions. Temporary copies are **not a security sandbox**. Use one NightProof process per checkout. Stop the dashboard with Ctrl+C before starting a command-line run.

```sh
bash start.sh -repo ../my-go-project -once
bash start.sh -repo ../my-go-project -watch 6h
```

Keep the computer awake and connected to power. Watch mode repeats after ten-minute breaks and saves a UTC log under `runs/watch-*.log`. Each run has a directory under `runs/` with checkpoints, events, a handover report and a patch when available. Resume an interrupted run with `bash start.sh -repo ../my-go-project -resume`. Review logs before sharing. Local snapshots can contain source code.

NightProof checks supported fenced Go test and build commands without a shell. It skips unsupported commands. Dependency downloads and cgo are disabled during checks. A missing package path can be replaced when a candidate builds successfully. You decide whether to apply the patch.

## How it works

Go serves the dashboard and performs the checks. A small Node.js bridge runs the Omega workflow with inspection, repair, verification and handover stages. The default agents use deterministic rules. Optional `NP_TIRION=1 bash start.sh` requires a configured Tirion CLI and may send candidate details to the provider. This integration has not been verified with a live account.

## Verify

```sh
npm ci --ignore-scripts
go test -race ./...
go vet ./...
bash check-recovery.sh
```

The recovery test kills the Omega process after inspection, resumes it, checks that inspection ran only once and applies the patch to a temporary copy.

See [Night Shift submission status](NIGHTSHIFT.md).
