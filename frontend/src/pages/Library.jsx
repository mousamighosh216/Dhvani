import { useCallback, useEffect, useMemo, useState } from 'react'
import * as api from '../api.js'
import { Crumbs, Empty, dur } from '../ui.jsx'
import { Icon } from '../ui.jsx'
import { useAuth, useLibrary } from '../store.jsx'
import { SongRow } from './Explore.jsx'


export function AddSong({ onAdded }) {
  const [msg, setMsg] = useState(null)
  const [busy, setBusy] = useState(false)

  async function submit(e) {
    e.preventDefault()
    const form = e.target
    const data = new FormData(form)

    const audio = data.get('audio')
    const youtubeUrl = data.get('youtube_url')?.trim()

    if ((!audio || !audio.size) && !youtubeUrl) {
      setMsg({
        ok: false,
        text: 'Please upload an audio file or provide a YouTube URL.'
      })
      return
    }

    setBusy(true)
    setMsg(null)

    try {
      const out = await api.addSong(Object.fromEntries(data.entries()))

      setMsg({
        ok: true,
        text: `Added “${out.song.title}” — ${out.fingerprints} fingerprints stored.`
      })

      form.reset()
      await onAdded?.()
    } catch (x) {
      setMsg({ ok: false, text: x.message })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card form" onSubmit={submit}>
      <div className="grid2">
        <input name="title" placeholder="Title *" required />
        <input name="artist" placeholder="Artist *" required />
        <input name="genre" placeholder="Genre" />
        <input
          name="cover_image_url"
          placeholder="Cover image URL (optional)"
          type="url"
        />
      </div>

      <label>
        YouTube URL (optional)
        <input
          name="youtube_url"
          type="url"
          placeholder="https://www.youtube.com/watch?v=..."
        />
      </label>

      <label>
        Audio file (optional)
        <input
          name="audio"
          type="file"
          accept="audio/*,video/*"
        />
      </label>

      <div className="between">
        <small className="muted">
          Provide an audio file or YouTube URL. Audio is fingerprinted
          and discarded; catalog details and fingerprints are public.
        </small>

        <button className="btn primary" disabled={busy}>
          {busy ? 'Fingerprinting…' : 'Add song'}
        </button>
      </div>

      {msg && (
        <p
          className={msg.ok ? 'teal small' : 'error'}
          role="status"
        >
          {msg.text}
        </p>
      )}
    </form>
  )
}


export default function Library() {
  const { stats } = useAuth()
  const { reload } = useLibrary()
  const [hist, setHist] = useState(null)
  const [uploads, setUploads] = useState(null)
  const [uploadErr, setUploadErr] = useState('')

  const loadUploads = useCallback(async () => {
    try { setUploads(await api.getUserUploads()); setUploadErr('') }
    catch (e) { setUploadErr(e.message) }
  }, [])
  const loadHistory = useCallback(async () => {
    try { setHist(await api.getHistory(200)) }
    catch { setHist([]) }
  }, [])
  useEffect(() => {
    loadHistory()
    reload().catch(() => {})
    loadUploads()
  }, [loadHistory, reload, loadUploads])

  const recent = useMemo(() => {
    const m = new Map()
    for (const h of hist || []) {
      const e = m.get(h.song.id) || { song: h.song, count: 0 }
      e.count++; m.set(h.song.id, e)
    }
    return [...m.values()].slice(0, 6)
  }, [hist])

  const cards = [['❤️', stats?.saved ?? 0, 'Songs saved'], ['🎵', stats?.identifications ?? 0, 'Tracks identified'], ['💿', stats?.unique_songs ?? 0, 'Unique songs']]

  return (
    <>
      <Crumbs here="Library" />
      <div className="wrap narrow2 section">
        <h1 className="h2s">Your Library</h1>
        <p className="muted">{stats?.collections ?? 0} collections · {recent.length} recently identified</p>
        <div className="stats3">{cards.map(([e, n, l]) => <div key={l} className="card stat"><span className="em">{e}</span><strong>{n}</strong><small>{l}</small></div>)}</div>

        <h5 className="sect gap">Recently Identified</h5>
        {hist === null ? <p className="muted">Loading…</p> : recent.length === 0
          ? <Empty title="Nothing identified yet">Songs you identify show up here. <a href="#/identify">Identify a song</a></Empty>
          : <ul className="card list">{recent.map((r, k) => (
            <SongRow key={r.song.id} song={r.song} right={<span className="muted small times">♫ {r.count}×</span>} />))}</ul>}

        <h5 className="sect gap">Grow the catalog</h5>
        <AddSong onAdded={loadUploads} />

        <h5 className="sect gap">Your uploads</h5>
        {uploadErr && <p className="error" role="alert">{uploadErr}</p>}
        {uploads === null ? <p className="muted">Loading uploads…</p> : uploads.length === 0
          ? <Empty title="No uploads yet">Songs you add to the shared catalog will appear here.</Empty>
          : <ul className="card list">{uploads.map(({ song }) => (
            <li key={song.id} className="li static">
              <span className="grow"><strong>{song.title}</strong><small>{song.artist}</small></span>
            </li>))}</ul>}
      </div>
    </>
  )
}
