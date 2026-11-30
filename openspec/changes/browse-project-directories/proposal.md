# Browse project directories

## Why

Operators need to discover a candidate project directory without registering or switching the active project.

## What Changes

- Add authenticated, read-only directory enumeration restricted to the canonical Home directory.
- Keep the selected candidate in the browser session only; defer project switching to a later change.
- Explicitly distinguish this limited enumeration from general-purpose filesystem reads.

## Impact

The local Web console gains an API and a browser UI. There is no storage migration or change to project state.
