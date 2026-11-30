import { useLayoutEffect, useRef, useState } from 'react'
import { get } from './api'
import { useLanguage } from './i18n'
import styles from './DirectoryBrowser.module.css'

type Listing = { current: string; parent: string; entries: { name: string; path: string }[]; skipped: boolean }

export function DirectoryBrowser({ token }: { token: string }) {
  const { t, error: formatError } = useLanguage()
  const [visible, setVisible] = useState(false)
  const [listing, setListing] = useState<Listing | null>(null)
  const [candidate, setCandidate] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const generation = useRef(0)
  const pathRef = useRef<HTMLParagraphElement>(null)
  const focusAfterNavigation = useRef(false)
  useLayoutEffect(() => {
    if (focusAfterNavigation.current && visible && listing) pathRef.current?.focus()
    focusAfterNavigation.current = false
  }, [listing, visible])
  const navigate = async (path = '') => {
    const id = ++generation.current
    setLoading(true); setError(null)
    try {
      const result = await get<Listing>(token, `/api/v1/directories${path ? `?path=${encodeURIComponent(path)}` : ''}`)
      if (generation.current === id) { focusAfterNavigation.current = path !== ''; setListing(result) }
    } catch (reason) {
      if (generation.current === id) setError(reason)
    } finally { if (generation.current === id) setLoading(false) }
  }
  const toggle = () => {
    if (visible) { generation.current++; setLoading(false); setVisible(false); return }
    setVisible(true); void navigate()
  }
  return <section className={styles.browser} aria-label={t('Directory browser')}>
    <button type="button" onClick={toggle} aria-expanded={visible}>{t(visible ? 'Close directory browser' : 'Browse directories')}</button>
    {candidate && <p className={styles.path}>{t('Session candidate: {path}', { path: candidate })}</p>}
    {visible && <div className={styles.content}>
      {loading && <p role="status">{t('Loading directories…')}</p>}
      {error != null && <p role="alert">{formatError(error)}</p>}
      {listing && <>
        <p ref={pathRef} tabIndex={-1} className={styles.path}>{listing.current}</p>
        <div className={styles.actions}>
          <button type="button" disabled={!listing.parent} onClick={() => void navigate(listing.parent)}>{t('Parent directory')}</button>
          <button type="button" onClick={() => setCandidate(listing.current)}>{t('Select this directory')}</button>
        </div>
        {listing.skipped && <p>{t('Some directories or links could not be shown.')}</p>}
        <ul className={styles.list}>{listing.entries.map((entry) => <li key={`${entry.name}-${entry.path}`}><button type="button" onClick={() => void navigate(entry.path)}>{entry.name}</button></li>)}</ul>
      </>}
    </div>}
  </section>
}
