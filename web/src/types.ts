export type Project = { id: string; name: string; path: string }
export type ErrorEnvelope = { error: { code: string; message: string } } | { error: string; preview?: InstallationPreview }
export type MessageRef = { key: string; args?: Record<string, string> }
export type Agent = {
  id: string
  status: string
  availability: string
  resourceKinds: string[]
  capabilities: string[]
}
export type Recommendation = {
  identifier: string
  description: string
  matchReason: string
  matchReasonRef?: MessageRef
  matchingEvidence?: { technology: string; field: string }[]
  confidence: string
  score: number
}
export type Technology = { id: string; label: string; category: string }
export type Evidence = { path: string; technology: string }
export type Resource = {
  target: string
  identifier: string
  path: string
  sourcePath?: string
  status: string
}
export type Finding = {
  scope?: 'global' | 'project'
  target?: string
  management?: 'managed' | 'unmanaged' | 'unknown'
  source?: string
  baseline?: string
  cleanupAvailable?: boolean
  path: string
  message: string
  code?: string
  messageRef?: MessageRef
  repairAction?: 'reconcile' | 'add_gitignore'
  guidance?: string
  guidanceRef?: MessageRef
}
export type Scope = {
  path: string
  status: string
  technologies: Technology[]
  evidence: Evidence[]
  diagnostics: Finding[]
  recommendations: Recommendation[]
  nextAction: string
}
export type RecommendationResult = {
  project: string
  scanComplete: boolean
  diagnostics: Finding[]
  scopes: Scope[]
}
export type Skill = {
  identifier: string
  name: string
  description: string
  tags: string[]
  compatibility: string[]
  provenance?: string
  source?: string
  sourceType?: string
  publisher?: string
  immutableRef?: string
  body?: string
}
export type SubAgent = {
  version: string
  id: string
  name: string
  role: string
  instructions: string
  skills?: string[]
  compatibility?: { agents?: string[] }
  requiredCapabilities?: string[]
}
export type SubAgentDiagnostic = { id?: string; path: string; message: string }
export type PlanChange = { path: string; action: string; actionRef?: MessageRef; detail?: string }
export type OperationPlan = {
  id: string
  projectId: string
  operation: string
  operationRef?: MessageRef
  version: string
  resourceKind: string
  changes: PlanChange[]
  warnings: string[]
  warningRefs?: (MessageRef | null)[]
  createdAt: string
  expiresAt: string
  forceReplacementConfirmed: boolean
}
export type LatestOperation = {
  operation: string
  operationRef?: MessageRef
  resourceKind: string
  at: string
  undoAvailable: boolean
  undoPreview?: { operation: string; operationRef?: MessageRef; changes: PlanChange[]; warnings: string[]; warningRefs?: (MessageRef | null)[] }
} | null

export type InstallationCatalog = { skills: Skill[]; targets: { id: string; label: string }[] }
export type InstallationPreview = {
  id: string
  skillIds: string[]
  targets: string[]
  plan: { operation: string; changes: { path: string; action: string; detail?: string }[] | null; warnings: string[] | null }
}

export type InstallationApplyResult = { result: { applied: boolean; stale: boolean } }

export type SyncMode = 'auto' | 'symlink-only' | 'copy-only'
export type SyncSource = {
  id: string
  identifier: string
  scope: 'global' | 'project'
  location: string
  target?: 'claude' | 'codex' | 'pi' | string
  path: string
  entryType?: string
  realPath?: string
  originalLink?: string
  linkChain?: { path: string; target: string }[]
  migrationEligible?: boolean
  identityConflict?: boolean
  resolvedIdentifier?: string
  checksum?: string
  modifiedAt?: string
  origin?: string
  originType?: string
  originRef?: string
  originSkillPath?: string
  installedAt?: string
  updatedAt?: string
  eligible: boolean
  problem?: string
  alreadyManaged?: boolean
  managedMaterial?: string
}
export type SyncSourceGroup = {
  id: string
  identifier: string
  checksum: string
  versionKey: string
  sources: SyncSource[]
  alreadyPresent: boolean
  conflict: boolean
  conflictReason?: string
  modifiedAt?: string
  newerLocalModification?: boolean
  existingCurrent?: string
  requiresCurrentChoice?: boolean
  makeCurrent?: boolean
}
export type SyncLocation = { scope: 'global' | 'project'; label: string; path: string }
export type SyncDiagnostic = { scope: 'global' | 'project'; path: string; message: string }
export type SyncInventory = {
  repositoryPath: string
  complete?: boolean
  locations: SyncLocation[]
  sources: SyncSource[]
  groups: SyncSourceGroup[]
  diagnostics: SyncDiagnostic[]
  globalResyncUndoAvailable: boolean
  projectResyncUndoAvailable: boolean
  globalMigrationUndoAvailable?: boolean
  projectMigrationUndoAvailable?: boolean
  updateUndoAvailable: boolean
}
export type SyncImportPreview = {
  repositoryPath: string
  groups: SyncSourceGroup[]
  selectedGroupIds: string[]
  currentChoices?: Record<string, string>
  currentChoiceRequired?: string[]
  identityChoices?: Record<string, 'entry' | 'resolved'>
  identityChoiceRequired?: string[]
  repositoryStates: Record<string, string>
  confirmationToken: string
}
export type SyncPlan = { id: string; scope?: string; plan: { operation: string; changes: PlanChange[]; warnings: string[] } }
export type SyncMigrationEntry = {
  sourceId: string
  scope: 'global' | 'project'
  location: string
  target: string
  entryPath: string
  originalLink: string
  linkChain: { path: string; target: string }[]
  realPath: string
  checksum: string
  identifier: string
  versionKey: string
  versionPath: string
  method: SyncMode
  impactWarning?: string
}
export type SyncMigrationPreview = {
  scope: 'global' | 'project'
  syncMode: SyncMode
  selectedSourceIds: string[]
  entries: SyncMigrationEntry[]
  plan: SyncPlan['plan']
  warnings: string[]
  confirmationToken: string
}
export type SyncRecoveryAction = 'complete' | 'rollback' | 'resolve-import'
export type SyncRecoveryStep = {
  id: string
  resource: string
  action: string
  beforeState?: string
  currentState?: string
  expectedAfter?: string
  classification: 'before' | 'after' | 'unchanged' | 'conflict' | string
  diagnostic?: string
}
export type SyncRecoveryCandidate = {
  batchId: string
  kind: string
  scope: string
  status: string
  actions: SyncRecoveryAction[]
  steps: SyncRecoveryStep[]
  diagnostic?: string
}
export type SyncRecoveryPreview = { batches: SyncRecoveryCandidate[] }
export type SkillUpdateItem = {
  id: string
  identifier: string
  scope: 'global' | 'project'
  path: string
  origin?: string
  originType?: string
  ref?: string
  status: 'local' | 'available' | 'up-to-date' | 'modified-locally' | 'unsupported' | 'failed' | string
  currentHash?: string
  upstreamHash?: string
  checkedAt: string
  problem?: string
  canUpdate: boolean
}
export type SkillUpdateCheck = { checkedAt: string; items: SkillUpdateItem[] }
export type SkillUpdatePreviewItem = {
  id: string
  identifier: string
  scope: 'global' | 'project'
  origin: string
  ref: string
  path: string
  currentHash: string
  upstreamHash: string
}
export type SkillUpdatePreview = { items: SkillUpdatePreviewItem[] }
