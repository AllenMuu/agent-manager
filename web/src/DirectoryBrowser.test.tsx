import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { DirectoryBrowser } from './DirectoryBrowser'
import { LanguageProvider } from './i18n'

afterEach(() => { cleanup(); window.localStorage.clear(); vi.unstubAllGlobals() })
it('browses and selects a candidate without posting or switching projects', async () => {
 const fetcher = vi.fn(async (url: string, _init?: RequestInit) => ({ ok: true, json: async () => url.includes('path=') ? {current:'/home/a',parent:'/home',entries:[],skipped:false} : {current:'/home',parent:'',entries:[{name:'a',path:'/home/a'}],skipped:false} }))
 vi.stubGlobal('fetch', fetcher)
 render(<LanguageProvider><DirectoryBrowser token="token" /></LanguageProvider>)
 fireEvent.click(screen.getByRole('button',{name:'Browse directories'}))
 fireEvent.click(await screen.findByRole('button',{name:'a'}))
 await waitFor(() => expect(screen.getByText('/home/a')).toBeInTheDocument())
 fireEvent.click(screen.getByRole('button',{name:'Select this directory'}))
 expect(screen.getByText('Session candidate: /home/a')).toBeInTheDocument()
 expect(fetcher.mock.calls.every(([,init]) => !init || !(init as RequestInit).method)).toBe(true)
})

it('keeps the last successful view after a failure and ignores stale navigation', async () => {
 let resolveSlow: (value: unknown) => void = () => {}
 const slow = new Promise((resolve) => { resolveSlow = resolve })
 vi.stubGlobal('fetch', vi.fn((url: string) => {
   if (url.includes('slow')) return slow
   if (url.includes('bad')) return Promise.resolve({ok:false,status:400,json:async()=>({error:{message:'Unavailable'}})})
   if (url.includes('fast')) return Promise.resolve({ok:true,json:async()=>({current:'/home/fast',parent:'/home',entries:[],skipped:false})})
   return Promise.resolve({ok:true,json:async()=>({current:'/home',parent:'',entries:[{name:'slow',path:'/home/slow'},{name:'fast',path:'/home/fast'},{name:'bad',path:'/home/bad'}],skipped:false})})
 }))
 render(<LanguageProvider><DirectoryBrowser token="token" /></LanguageProvider>)
 fireEvent.click(screen.getByRole('button',{name:'Browse directories'}))
 fireEvent.click(await screen.findByRole('button',{name:'slow'}))
 fireEvent.click(screen.getByRole('button',{name:'bad'}))
 expect(await screen.findByRole('alert')).toHaveTextContent('Unavailable')
 expect(screen.getByText('/home')).toBeInTheDocument()
 fireEvent.click(screen.getByRole('button',{name:'fast'}))
 expect(await screen.findByText('/home/fast')).toBeInTheDocument()
 await act(async () => { resolveSlow({ok:true,json:async()=>({current:'/home/slow',parent:'/home',entries:[],skipped:false})}); await slow })
 await waitFor(() => expect(screen.getByText('/home/fast')).toBeInTheDocument())
 expect(screen.queryByText('/home/slow')).not.toBeInTheDocument()
})

it('moves focus after successful navigation and preserves it on failure', async () => {
 vi.stubGlobal('fetch',vi.fn(async (url:string) => {
   if (url.includes('bad')) return {ok:false,status:400,json:async()=>({error:{message:'Unavailable'}})}
   if (url.includes('child')) return {ok:true,json:async()=>({current:'/home/child',parent:'/home',entries:[{name:'bad',path:'/home/child/bad'}],skipped:false})}
   return {ok:true,json:async()=>({current:'/home',parent:'',entries:[{name:'child',path:'/home/child'}],skipped:false})}
 }))
 render(<LanguageProvider><DirectoryBrowser token="token" /></LanguageProvider>)
 fireEvent.click(screen.getByRole('button',{name:'Browse directories'}))
 const child=await screen.findByRole('button',{name:'child'});child.focus();fireEvent.click(child)
 const title=await screen.findByText('/home/child'); await waitFor(()=>expect(title).toHaveFocus())
 const bad=screen.getByRole('button',{name:'bad'});bad.focus();fireEvent.click(bad)
 expect(await screen.findByRole('alert')).toHaveTextContent('Unavailable');expect(bad).toHaveFocus()
 const parent=screen.getByRole('button',{name:'Parent directory'});parent.focus();fireEvent.click(parent)
 await waitFor(()=>expect(screen.getByText('/home')).toHaveFocus())
})

it('ignores a pending request after the browser is closed', async () => {
 let resolvePending: (value: unknown) => void = () => {}
 const pending = new Promise((resolve) => { resolvePending = resolve })
 vi.stubGlobal('fetch',vi.fn(() => pending))
 render(<LanguageProvider><DirectoryBrowser token="token" /></LanguageProvider>)
 fireEvent.click(screen.getByRole('button',{name:'Browse directories'}))
 expect(screen.getByRole('status')).toBeInTheDocument()
 fireEvent.click(screen.getByRole('button',{name:'Close directory browser'}))
 await act(async () => { resolvePending({ok:true,json:async()=>({current:'/home/stale',parent:'/home',entries:[],skipped:false})}); await pending })
 expect(screen.queryByText('/home/stale')).not.toBeInTheDocument()
 expect(screen.getByRole('button',{name:'Browse directories'})).toHaveAttribute('aria-expanded','false')
})

it.each(['en','zh-CN'])('uses the same wrapping rule for a long candidate in %s', async (locale) => {
 window.localStorage.setItem('agent-manager.console-language',locale)
 const longPath='/home/'+ 'x'.repeat(185)
 vi.stubGlobal('fetch',vi.fn(async()=>({ok:true,json:async()=>({current:longPath,parent:'/home',entries:[],skipped:false})})))
 render(<LanguageProvider><DirectoryBrowser token="token" /></LanguageProvider>)
 fireEvent.click(screen.getByRole('button',{name:/Browse directories|浏览目录/}))
 expect(document.documentElement.lang).toBe(locale)
 const current=await screen.findByText(longPath)
 fireEvent.click(screen.getByRole('button',{name:/Select this directory|选择此目录/}))
 const candidate=screen.getByText((text)=>text.includes(longPath) && text!==longPath)
 expect(candidate.className).toBe(current.className)
})
