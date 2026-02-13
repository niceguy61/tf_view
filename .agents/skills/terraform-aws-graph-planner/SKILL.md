---
name: terraform-aws-graph-planner
description: Build or update Go workflows that parse Terraform plan/state JSON and produce module-centric AWS architecture graph data. Use when tasks involve terraform/plan.json, terraform.tfstate.json, module grouping, dependency extraction, node/edge normalization, or backend graph APIs for architecture visualization.
---

# Terraform AWS Graph Planner

Define and maintain the backend data workflow for Terraform-to-graph conversion.

## Inputs

- Read Terraform JSON from `terraform/plan.json` by default.
- Support equivalent state JSON input (`terraform.tfstate.json`) when explicitly requested.
- Treat uploaded JSON as untrusted input and validate structure before graph generation.

## Output Contract

Produce a normalized graph model with these collections:

- `modules`: module path, display name, parent module, resource counts
- `nodes`: stable id, module path, Terraform address, AWS service/resource type, display label, icon key
- `edges`: source id, target id, dependency kind (`references` | `depends_on` | `implicit`), confidence
- `meta`: source filename, generation timestamp, warnings

Keep ids deterministic across runs for the same input.

## Parsing Workflow

1. Extract `planned_values.root_module` and recursively traverse `child_modules`.
2. Parse each resource address into module path + resource type + resource name.
3. Build module hierarchy map first, then assign resources to modules.
4. Capture dependencies from explicit `depends_on` lists.
5. Infer additional dependencies from Terraform expressions only when clear and low risk.
6. Emit warnings for unresolved references instead of failing entire generation.

## Backend Design Rules (Go)

- Keep parser, graph builder, and transport layers separate packages.
- Return structured errors with machine-readable codes.
- Use table-driven tests for parser edge cases.
- Preserve unknown fields in diagnostics to simplify future schema updates.

## View Requirements

Support three first-class query modes:

- Full architecture graph
- Single-module isolated view
- Dependency-focused subgraph (upstream/downstream depth filters)

Expose filters for module path, AWS service type, and free-text search.

## Safety and Robustness

- Reject files above configurable max size.
- Reject invalid JSON with precise line/column messages when possible.
- Do not execute Terraform CLI during parse-only tasks.
- Never mutate the uploaded source file.