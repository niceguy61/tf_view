---
name: aws-icon-resolution
description: Resolve AWS architecture icons for Terraform-derived resources in this repository. Use when mapping resource/service types to files under icons/, defining fallback icon logic, or maintaining deterministic icon selection for architecture graph rendering.
---

# AWS Icon Resolution

Map Terraform resource semantics to AWS official icons in `icons/`.

## Inputs

- Graph node metadata containing Terraform resource type (for example `aws_vpc`, `aws_subnet`, `aws_ecs_service`).
- Icon inventory rooted at `icons/`.

## Resolution Pipeline

1. Normalize Terraform type to canonical AWS service key.
2. Attempt exact resource-level match (best specificity).
3. Fallback to service-level architecture icon.
4. Fallback to category/group icon.
5. Fallback to generic AWS cloud icon.

Record which fallback level was used in node metadata.

## File Selection Rules

- Prefer `.svg` for web rendering.
- Prefer 64px or nearest available consistent size when multiple variants exist.
- Avoid dark-mode-only assets unless the UI theme is explicitly dark.
- Use stable relative paths to avoid environment-specific absolute paths.

## Mapping Hygiene

- Keep a central mapping table under version control.
- Add aliases for common Terraform naming drift.
- Validate that each mapped icon file exists during build/test.
- Emit warnings for unmapped services; do not silently drop icon assignment.

## UI Interop

Return icon fields for each node:

- `icon.path`
- `icon.format`
- `icon.fallback_level`
- `icon.service_key`

Ensure the renderer can display a readable label when icon loading fails.