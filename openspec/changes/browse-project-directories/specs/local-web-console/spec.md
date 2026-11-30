## ADDED Requirements

### Requirement: Browse directories within Home

The authenticated local console MUST allow read-only enumeration of directories within the canonical user Home. The initially displayed directory MUST be the current project if it is within Home, otherwise Home. The Home parent MUST be empty. The API MUST NOT expose file contents or file entries. Selecting a directory MUST only update a session candidate and MUST NOT register or switch a project, change files, journals, or plans.

#### Scenario: Navigate and select
- **WHEN** an authenticated operator navigates into a readable directory and selects it
- **THEN** the console displays its canonical Home-contained path as a session candidate without changing the active project

#### Scenario: Reject escape and invalid targets
- **WHEN** a requested path escapes Home, is missing, unreadable, cyclic, or resolves through a link outside Home
- **THEN** the request fails with a comprehensible error that does not disclose the outside target

#### Scenario: Safe directory links
- **WHEN** a relative or absolute directory link resolves within Home on macOS or Linux
- **THEN** it can be browsed through the fixed Home root, subject to bounded component resolution

#### Scenario: Invalid child link
- **WHEN** a listed directory contains an invalid, inaccessible, unsupported or outside link
- **THEN** the entry is omitted and the response indicates that entries were skipped

#### Scenario: Concurrent replacement
- **WHEN** a link or ancestor is replaced while a request is processed
- **THEN** enumeration remains confined to the originally opened Home root and detectable identity changes cause failure

#### Scenario: Untrusted request
- **WHEN** a request lacks a valid session or violates the existing host, origin, or loopback rules
- **THEN** the console rejects it before directory enumeration

#### Scenario: Platform limitations
- **WHEN** native Windows cannot safely resolve a link with the available root operations
- **THEN** the browser rejects or skips it without falling back to unrestricted path access
- **AND** on other unsupported systems the browsing API fails closed while the console remains usable

#### Scenario: Asynchronous navigation
- **WHEN** navigation responses arrive out of order or a request fails
- **THEN** the newest request controls the view and failures retain the last successful directory
