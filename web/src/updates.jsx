import React, { useEffect, useRef, useState } from 'react'
import { Download, ExternalLink, RotateCw, X } from 'lucide-react'
import './updates.css'

const descriptions = {
  idle: 'Ожидаем проверку релиза.',
  checking: 'Проверяем релизы GitHub…',
  current: 'Установлена последняя версия.',
  downloading: 'Скачиваем и проверяем новую сборку.',
  ready: 'Сборка скачана. Она запустится при следующем открытии тренажёра.',
  offline: 'Проверка GitHub отключена для этого запуска.',
}

export function Updates({ request }) {
  const panel = useRef(null)
  const [status, setStatus] = useState(null)
  const [restart, setRestart] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    let timer
    async function poll() {
      let delay = 12000
      try {
        const next = await request('update')
        if (!active) return
        setStatus(next)
        if (next.phase === 'checking' || next.phase === 'downloading') delay = 1000
      } catch {
        if (!active) return
      }
      timer = setTimeout(poll, delay)
    }
    if (!restart) poll()
    return () => { active = false; clearTimeout(timer) }
  }, [request, restart])

  useEffect(() => {
    if (!restart) return
    const deadline = Date.now() + 100000
    let active = true
    let timer
    async function waitForUpdate() {
      try {
        const response = await fetch('/api/health', { cache: 'no-store', signal: AbortSignal.timeout(1800) })
        if (!active) return
        if (response.ok && response.headers.get('X-SQL-Trainer-Version') === restart) {
          window.location.reload()
          return
        }
      } catch {
        if (!active) return
      }
      if (Date.now() >= deadline) {
        setError('Новая версия не ответила. Откройте тренажёр снова с привычного значка.')
        setRestart('')
        return
      }
      timer = setTimeout(waitForUpdate, 900)
    }
    waitForUpdate()
    return () => { active = false; clearTimeout(timer) }
  }, [restart])

  async function check() {
    setError('')
    try { setStatus(await request('update/check', {})) }
    catch (e) { setError(e.message) }
  }

  async function apply() {
    setError('')
    const version = status.version
    setRestart(version)
    try { await request('update/restart', { version }) }
    catch (e) { setRestart(''); setError(e.message) }
  }

  const phase = status?.phase ?? 'idle'
  const ready = phase === 'ready' || phase === 'retry'
  const working = phase === 'checking' || phase === 'downloading'
  const downloaded = working && status?.total ? Math.min(100, Math.floor(100 * status.downloaded / status.total)) : 0
  return <>
    <button className={'updates-button' + (ready ? ' update-ready' : '')} type="button" onClick={() => panel.current.showModal()}>
      <Download size={17}/><span>Обновления</span>{ready ? <strong>{status.version}</strong> : status?.current && <small>{status.current}</small>}
    </button>
    <dialog className="ai-dialog update-dialog" ref={panel} aria-label="Обновления" onCancel={event => { if (restart) event.preventDefault() }}>
      <div className="list-heading">
        <h2>Обновления</h2>
        <button type="button" className="button secondary icon-only" aria-label="Закрыть обновления" disabled={Boolean(restart)} onClick={() => panel.current.close()}><X size={18}/></button>
      </div>
      {status?.current && <p className="format">Установленная версия {status.current}</p>}
      <p className="update-status" role="status">{restart ? 'Перезапускаем тренажёр…' : status?.message || descriptions[phase]}</p>
      {phase === 'downloading' && !restart && <div className="update-progress"><progress value={downloaded} max={100} aria-label="Загрузка обновления"/><span>{downloaded}%</span></div>}
      {error && <p className="error" role="alert">{error}</p>}
      <div className="study-actions">
        {ready && <button className="button primary" disabled={Boolean(restart)} onClick={apply}><RotateCw size={17}/> Перезапустить сейчас</button>}
        {!ready && <button className="button secondary" disabled={working || Boolean(restart) || phase === 'offline'} onClick={check}><RotateCw size={17}/> Проверить</button>}
        {status?.releaseUrl && <a className="button secondary" href={status.releaseUrl} target="_blank" rel="noopener noreferrer">Релизы GitHub <ExternalLink size={15}/></a>}
      </div>
    </dialog>
  </>
}
