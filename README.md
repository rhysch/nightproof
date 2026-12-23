# NightProof

NightProof checks the Go commands in your README, recovers after interruption, and suggests verified fixes.

## Demo

[![Watch the NightProof demo](demo/preview.jpg)](demo/NightProof.mp4)

Click the preview to play or download the 73-second video.

## Run

Install [Go 1.22+](https://go.dev/dl/). Optional: Node.js 22.18+ and npm for Omega.

- Windows: double-click `Start.cmd`
- macOS: double-click `Start.command`
- Linux or WSL: run `bash start.sh`

Keep the terminal open and visit the localhost URL it prints.

## Try it

Click **Test recovery**, wait for **Interrupted**, then click **Resume**. Review and download the suggested patch in the dashboard.

To check another Go project, run `bash start.sh -repo ../your-project -once`. Use only projects you trust. Checks run project code with your user permissions.

The first start may take a few minutes to install Omega. No API key is needed. If Node or Omega is unavailable, NightProof starts in Go-only mode.
