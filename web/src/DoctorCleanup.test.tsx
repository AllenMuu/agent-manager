import { afterEach, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { App } from './App'
import { LanguageProvider } from './i18n'

afterEach(() => { cleanup(); vi.unstubAllGlobals(); window.localStorage.clear(); window.sessionStorage.clear() })

it.each([true, false])('shows Global ownership evidence and confirms exact-path cleanup while preserving unknown copies (project=%s)', async (hasProject) => {
  const project = { id: 'sample', name: 'sample', path: '/workspace/sample' }
  const path = '/home/user/.codex/skills/demo'
  const calls: { route: string; body?: BodyInit | null }[] = []
  const json = (data: unknown) => new Response(JSON.stringify(data), { headers: { 'Content-Type': 'application/json' } })
  vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const route = String(input); calls.push({ route, body: init.body })
    if (route === '/api/v1/system') return json(hasProject ? { project } : {})
    if (route.endsWith('/agents')) return json({ agents: [] })
    if (route.endsWith('/resources')) return json({ resources: [] })
    if (route.endsWith('/recommendations')) return json({ project: project.path, scanComplete: true, diagnostics: [], scopes: [] })
    if (route.endsWith('/diagnostics')) return json({ findings: [
      { path, scope: 'global', management: 'managed', source: '/library/demo', baseline: 'abc123', message: 'managed copy matches its recorded baseline', cleanupAvailable: true },
      { path: '/workspace/sample/.codex/skills/changed', scope: 'project', management: 'unknown', message: 'recorded copy content changed', cleanupAvailable: false },
    ] })
    if (route.endsWith('/plans/doctor-cleanup')) return json({ plan: { id: 'cleanup', projectId: 'sample', operation: 'remove', version: 'v1', resourceKind: 'skill', changes: [{ path, action: 'remove managed copy' }], warnings: [], createdAt: '2026-12-03T00:00:00Z', expiresAt: '2026-12-03T00:10:00Z' } })
    if (route.endsWith('/execute')) return json({ operation: 'remove', status: 'completed' })
    return json({})
  }))
  window.history.replaceState(null, '', '/#session=tab-secret')
  render(<LanguageProvider><App /></LanguageProvider>)
  if (hasProject) expect(await screen.findByText('sample')).toBeInTheDocument()
  fireEvent.click(await screen.findByRole('button', { name: /Diagnostics/ }))
  expect(await screen.findByText(path)).toBeInTheDocument()
  expect(screen.getByText('abc123')).toBeInTheDocument()
  expect(screen.getByText('/library/demo')).toBeInTheDocument()
  expect(screen.getByText('unknown')).toBeInTheDocument()
  expect(screen.getAllByRole('button', { name: 'Preview removal' })).toHaveLength(1)
  fireEvent.click(screen.getByRole('button', { name: 'Simplified Chinese' }))
  expect(screen.getByRole('button', { name: '预览移除' })).toBeInTheDocument()
  expect(screen.getByText('已托管')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'English' }))
  fireEvent.click(screen.getByRole('button', { name: 'Preview removal' }))
  expect(await screen.findByRole('button', { name: 'Confirm and apply' })).toBeInTheDocument()
  expect(calls.some(c => c.route.endsWith('/execute'))).toBe(false)
  const preview = calls.find(c => c.route.endsWith('/plans/doctor-cleanup'))
  expect(JSON.parse(String(preview?.body))).toEqual({ path, scope: 'global' })
  fireEvent.click(screen.getByRole('button', { name: 'Confirm and apply' }))
  await waitFor(() => expect(calls.some(c => c.route === '/api/v1/plans/cleanup/execute')).toBe(true))
})
