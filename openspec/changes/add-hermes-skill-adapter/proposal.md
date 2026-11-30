## Why

The Skill manager currently exposes three agents and cannot manage Hermes Skill locations. Hermes project discovery also depends on native trust configuration, while profile-specific global roots require an explicit safety boundary.

## What Changes

- Add Hermes Skill support across the shared lifecycle, CLI and console; leave Hermes SubAgent unsupported.
- Bind previews and journal operations to the verified native target root, selected project location, and directory identity.
- Preserve existing materialization modes and distinguish installed files from native discovery evidence.

## Capabilities

### New Capabilities
- `hermes-skill-placement`: Protected Hermes Skill placement and native discovery boundaries.

### Modified Capabilities
- `project-skill-installation`: Extend guarded installation to Hermes while preserving existing target behavior.

## Impact

Adapter, installation, lifecycle, CLI and console; operation plans and journal target context may require compatible extensions. Existing managed files are not migrated. No trust configuration is modified. Real WSL and agent discovery require separately recorded environment evidence.
