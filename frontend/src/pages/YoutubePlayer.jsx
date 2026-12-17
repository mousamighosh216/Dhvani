
import { useState } from 'react'

function getYouTubeId(rawUrl) {
  if (!rawUrl) return null

  try {
    const url = new URL(rawUrl)
    const host = url.hostname.toLowerCase().replace(/^www\./, '')
    let id = null

    if (host === 'youtu.be') {
      id = url.pathname.split('/').filter(Boolean)[0]
    } else if (
      ['youtube.com', 'm.youtube.com', 'music.youtube.com'].includes(host)
    ) {
      if (url.pathname === '/watch') {
        id = url.searchParams.get('v')
      } else {
        const parts = url.pathname.split('/').filter(Boolean)
        if (['embed', 'shorts', 'live'].includes(parts[0])) {
          id = parts[1]
        }
      }
    }

    return /^[a-zA-Z0-9_-]{11}$/.test(id || '') ? id : null
  } catch {
    return null
  }
}

export default function YouTubePlayer({ url, startAt = 0 }) {
  const [open, setOpen] = useState(false)
  const videoId = getYouTubeId(url)

  if (!videoId) return null

  const start = Math.max(0, Math.floor(Number(startAt) || 0))
  const embedUrl =
    `https://www.youtube-nocookie.com/embed/${videoId}?start=${start}&autoplay=1&rel=0`

  return (
    <div className="yt-section">
      {!open ? (
        <button
          type="button"
          className="btn soft"
          onClick={() => setOpen(true)}
        >
          ▶ Watch on YouTube
        </button>
      ) : (
        <>
          <div
            className="yt-player"
            style={{
              position: 'relative',
              width: '100%',
              aspectRatio: '16 / 9',
              overflow: 'hidden',
              borderRadius: 12
            }}
          >
            <iframe
              src={embedUrl}
              title="YouTube song video"
              loading="lazy"
              allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; web-share"
              referrerPolicy="strict-origin-when-cross-origin"
              allowFullScreen
              style={{
                position: 'absolute',
                inset: 0,
                width: '100%',
                height: '100%',
                border: 0
              }}
            />
          </div>

          <div className="between" style={{ marginTop: 10 }}>
            <a
              className="btn ghost"
              href={`https://www.youtube.com/watch?v=${videoId}&t=${start}s`}
              target="_blank"
              rel="noopener noreferrer"
            >
              Open on YouTube ↗
            </a>

            <button
              type="button"
              className="btn ghost"
              onClick={() => setOpen(false)}
            >
              Close video
            </button>
          </div>
        </>
      )}
    </div>
  )
}
