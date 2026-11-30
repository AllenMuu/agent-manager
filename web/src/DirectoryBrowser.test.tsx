import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { DirectoryBrowser } from './DirectoryBrowser'
import { LanguageProvider } from './i18n'

afterEach(() => { cleanup(); vi.unstubAllGlobals() })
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
 resolveSlow({ok:true,json:async()=>({current:'/home/slow',parent:'/home',entries:[],skipped:false})})
 await waitFor(() => expect(screen.getByText('/home/fast')).toBeInTheDocument())
 expect(screen.queryByText('/home/slow')).not.toBeInTheDocument()
})
