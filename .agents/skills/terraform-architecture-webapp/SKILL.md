---
name: terraform-architecture-webapp
description: Build or extend a Go-based web application that accepts uploaded Terraform JSON and visualizes module-oriented AWS architecture and dependencies. Use when implementing upload APIs, graph endpoints, module filters, dependency exploration, or frontend views for architecture diagrams.
---

# Terraform Architecture Webapp

Implement the end-user application for uploading Terraform JSON and exploring AWS architecture views.

## Product Scope

Deliver a web app with:

- JSON upload (drag/drop or file picker)
- Full architecture graph view
- Module-separated view
- Dependency exploration view

Target input file is `terraform/plan.json`, with support for uploaded equivalents.

## Backend Responsibilities (Go)

- Provide upload endpoint with size/type validation.
- Parse JSON into normalized graph data.
- Expose read endpoints for:
  - complete graph
  - module list + per-module graph
  - dependency subgraph with depth and direction
- Cache parsed graph in memory keyed by upload session id.

## Frontend Responsibilities

- Render graph nodes/edges with pan/zoom.
- Toggle between architecture/module/dependency tabs.
- Filter by module and AWS service.
- Show node detail drawer: Terraform address, module path, dependencies, icon.

## API Contract Guidance

Use explicit DTOs and versioned responses:

- `POST /api/v1/upload`
- `GET /api/v1/graph`
- `GET /api/v1/modules`
- `GET /api/v1/modules/{moduleId}/graph`
- `GET /api/v1/dependencies?nodeId=...&direction=upstream|downstream&depth=...`

Return warnings and partial-success metadata for imperfect Terraform JSON.

## Dependency Visualization Rules

- Distinguish explicit vs inferred dependencies with edge style.
- Prevent unreadable hairball defaults: start with module clustering enabled.
- Keep layout deterministic where possible for comparable screenshots and reviews.

## Non-Functional Requirements

- Ensure mobile and desktop usability.
- Keep initial load fast by lazy-loading heavy graph assets.
- Log parse and mapping warnings for debugging.
- Add regression tests for upload parsing and module/dependency endpoints.