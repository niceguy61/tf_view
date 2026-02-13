# Terraform AWS Architecture Viewer
[![English](https://img.shields.io/badge/Language-English-0f766e?style=for-the-badge)](README.md)
[![Korean](https://img.shields.io/badge/Language-한국어-334155?style=for-the-badge)](README.ko.md)

Visualize Terraform infrastructure as an AWS-style architecture map with module/resource dependency links.

## Features
- AWS-style nested layout: Cloud -> Region -> VPC -> AZ -> Subnet
- Module view and dependency view
- JSON upload support (`plan.json` / `terraform show -json` output)
- HCL folder scan support
- Node detail panel (scope, placement class, AZ, subnet, CIDR)

## Screenshot
Initial screen:
![Terraform AWS Architecture Viewer initial screen](docs/app-home.png)

After `Scan Folder`:
![Terraform AWS Architecture Viewer scanned graph](docs/app-scanned.png)

## Why This Tool
- Lightweight approach for fast implementation and iteration
- Cleaner architecture/dependency readability than raw `terraform graph` (DOT/Graphviz)
- No paid model dependency required
- Can work directly with your existing Terraform folder via volume mount
- Practical baseline for stable internal usage with further hardening

## Run with Docker (Recommended)
Use bind mount so the app can scan your Terraform folder directly:

```powershell
docker rm -f tfview 2>$null
docker run -d --name tfview -p 8090:8090 `
  --mount type=bind,source="D:/your/terraform",target=/app/terraform `
  tfview:latest
```

Open: `http://localhost:8090`

## First Screen Flow
On first load, choose one source:
1. `Scan Folder` (default path: `/app/terraform`, or enter a custom path)
2. Upload a Terraform JSON file

## File Upload Workflow (`terraform plan` -> JSON)
If you want to use file upload instead of folder scan:

```powershell
terraform plan -out plan.out
terraform show -json plan.out > plan.json
```

Then upload `plan.json` from the first screen.

## API Endpoints
- `POST /api/v1/upload`
- `POST /api/v1/scan?dir=<path>`
- `GET /api/v1/graph?sessionId=<id>`
- `GET /api/v1/modules?sessionId=<id>`
- `GET /api/v1/modules/{moduleId}/graph?sessionId=<id>`
- `GET /api/v1/dependencies?sessionId=<id>&nodeId=<id>&direction=downstream&depth=2`

## Local Run
```powershell
go run ./cmd/server
```

Environment variables:
- `PORT` (default: `8090`)
- `TERRAFORM_DIR` (default: `/app/terraform`)

## Contributing
PRs are welcome. If you have improvements for parsing accuracy, layout quality, or UX, feel free to open a pull request.

## Acknowledgements
- Built with OpenAI Codex (assistant-driven development).
- AWS architecture iconography and diagram references: https://aws.amazon.com/ko/architecture/icons/
