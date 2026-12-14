import React, { useEffect, useRef, useState } from 'react'
import { ArrowRight, BookOpen, Check, ChevronDown, ChevronLeft, ChevronRight, Clipboard, ExternalLink, FlaskConical, PartyPopper, Sparkles, X } from 'lucide-react'
import { examNotes, stages } from './study-content'

export function AskAI({ title, question, schema, answer, feedback }) {
  const dialog = useRef(null)
  const field = useRef(null)
  const [prompt, setPrompt] = useState('')
  const [status, setStatus] = useState('')
  const [prefill, setPrefill] = useState(false)
  const providers = [
    ['ChatGPT', 'https://chatgpt.com/', true],
    ['Claude', 'https://claude.ai/new', true],
    ['Gemini', 'https://gemini.google.com/app', false],
    ['DeepSeek', 'https://chat.deepseek.com/', false],
  ]
  function show() {
    setStatus('')
    setPrefill(false)
    setPrompt(['Помоги разобраться в учебной задаче по базам данных. Дай подсказку к следующему шагу и объясни правило.',
      'Тема: ' + title, schema && 'Схема или исходные данные:\n' + schema,
      'Вопрос:\n' + question, answer?.trim() && 'Моя попытка:\n' + answer,
      feedback && 'Обратная связь тренажёра:\n' + feedback,
    ].filter(Boolean).join('\n\n'))
    dialog.current.showModal()
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(prompt)
      setStatus('Промпт скопирован. Вставьте его в поле чата.')
    } catch {
      field.current.focus()
      field.current.select()
      setStatus('Текст выделен. Скопируйте его с помощью Ctrl+C.')
    }
  }
  return <>
    <button className="button secondary ask-ai" type="button" onClick={show}><Sparkles size={16}/> Спросить ИИ</button>
    <dialog ref={dialog} className="ai-dialog" aria-label="Спросить ИИ">
      <div className="list-heading"><h2>Спросить ИИ</h2><button className="button secondary icon-only" type="button" aria-label="Закрыть" onClick={() => dialog.current.close()}><X size={18}/></button></div>
      <label className="field-label">Промпт
        <textarea ref={field} rows={8} value={prompt} onChange={event => setPrompt(event.target.value)} />
      </label>
      <label className="ai-option"><input type="checkbox" checked={prefill} onChange={event => setPrefill(event.target.checked)} />
        Я вошёл в ChatGPT или Claude в этом браузере. Попробовать открыть с текстом.
      </label>
      <div className="study-actions">
        <button type="button" className="button primary" onClick={copy}><Clipboard size={16}/> Скопировать</button>
        {providers.map(([name, url, supportsDraft]) => {
          const attempt = supportsDraft && prefill && prompt.trim() && prompt.length <= 2200
          return <a key={name} className="button secondary" href={attempt ? url + '?q=' + encodeURIComponent(prompt) : url}
            target="_blank" rel="noopener noreferrer" onClick={attempt ? undefined : copy}>
            {name} <ExternalLink size={14}/>
          </a>
        })}
      </div>
      <p className="format">Если текст не появился в новом чате, вставьте его из буфера обмена.</p>
      <p className="format" role="status">{status}</p>
    </dialog>
  </>
}

export function labIsComplete(attempts, number, variant) {
  return Object.entries(attempts).some(([key, attempt]) => {
    const [lab, selected] = key.split(':').map(Number)
    return attempt.complete && lab === number && (number === 1 || selected === variant)
  })
}

export function trackTotals({ attempts, variant, viewed, progress, controls }) {
  let total = 0
  let complete = 0
  for (const stage of stages) {
    total += stage.notes.length + stage.labs.length + stage.practice.length + Number(Boolean(stage.control))
    complete += stage.notes.filter(n => viewed[n]).length
    complete += stage.labs.filter(n => labIsComplete(attempts, n, variant)).length
    complete += stage.practice.filter(id => progress[id]?.correct).length
    complete += Number(Boolean(stage.control && controls[stage.control]?.best >= 8))
  }
  return { complete, total, percent: Math.floor(100 * complete / total) }
}

export function StudyTrack({ catalog, variant, totals, attempts, viewed, progress, controls, openLab, openTheory, openPractice, openControl }) {
  return <>
    <header className="page-heading"><h1>С нуля до автомата</h1><p>Теория по списку к экзамену, лабораторные и три пробные контрольные.</p></header>
    <div className="panel track-meter">
      <div><h2>Прогресс трека</h2><p>{totals.complete} из {totals.total} шагов · лабораторный вариант {variant}</p></div>
      <strong>{totals.percent}%</strong>
      <progress value={totals.complete} max={totals.total} aria-label="Прогресс трека"/>
    </div>
    <div className="track-grid">
      {stages.map(stage => <section key={stage.title} className="panel track-stage">
        <h2>{stage.title}</h2><p>{stage.text}</p>
        <div className="track-links">
          <button onClick={() => openTheory(stage.notes[0])}><BookOpen size={16}/><span>Теория · {stage.notes.filter(n => viewed[n]).length}/{stage.notes.length}</span><ChevronRight size={16}/></button>
          {stage.labs.map(n => <button key={n} onClick={() => openLab(n)}><FlaskConical size={16}/><span>ЛР {n}</span>{labIsComplete(attempts, n, variant) ? <Check className="solved" size={16}/> : <ChevronRight size={16}/>}</button>)}
          {stage.practice.map(id => {
            const task = catalog.tasks.find(item => item.id === id)
            return <button key={id} onClick={() => openPractice(task)}><ChevronRight size={16}/><span>{task.title}</span>{progress[id]?.correct ? <Check className="solved" size={16}/> : <span/>}</button>
          })}
          {stage.control && <button className="track-control" onClick={() => openControl(stage.control)}><ArrowRight size={16}/><span>Контрольная {stage.control}<small>{controls[stage.control]?.best === undefined ? 'Для прогресса нужно 8 из 10' : 'Лучший результат: ' + controls[stage.control].best + '/10'}</small></span>{controls[stage.control]?.best >= 8 ? <Check className="solved" size={16}/> : <ChevronRight size={16}/>}</button>}
        </div>
      </section>)}
    </div>
  </>
}

export function ExamReference({ selected, select, viewed, mark }) {
  const [query, setQuery] = useState('')
  const [recall, setRecall] = useState(false)
  const [revealed, setRevealed] = useState(null)
  const notes = examNotes.map((entry, index) => ({ number: index + 1, entry }))
  const shown = notes.filter(({ number, entry }) => (number + ' ' + entry[0] + ' ' + entry[2]).toLocaleLowerCase('ru').includes(query.trim().toLocaleLowerCase('ru')))
  const [title, page, text] = examNotes[selected - 1]
  function go(number) { select(number); setRevealed(null) }
  return <section className="reference-section">
    <div className="section-head"><div><h2>Вопросы к экзамену</h2><p>Конспект по списку вопросов и лекциям Л. В. Логановой.</p></div></div>
    <div className="reference-layout">
      <aside className="panel task-list">
        <label className="study-search">Поиск по вопросам<input type="search" value={query} onChange={e => setQuery(e.target.value)}/></label>
        <div className="task-links">
          {shown.map(({ number, entry }) => <button key={number} aria-current={number === selected ? 'true' : undefined} onClick={() => go(number)}>
            <span className="task-index">{number}</span><span>{entry[0]}</span>{viewed[number] ? <Check className="solved" size={15}/> : <span/>}
          </button>)}
          {!shown.length && <p>Совпадений нет.</p>}
        </div>
      </aside>
      <article className="panel task reference-note">
        <p className="topic-label">Вопрос {selected} из {examNotes.length}</p>
        <h2>{title}</h2><p className="format">Лекции Логановой, стр. {page} и далее</p>
        <label className="ai-option"><input type="checkbox" checked={recall} onChange={e => { setRecall(e.target.checked); setRevealed(null) }}/> Самопроверка</label>
        {recall && revealed !== selected
          ? <button className="button secondary" onClick={() => setRevealed(selected)}>Показать конспект <ChevronDown size={16}/></button>
          : <p className="note-text">{text}</p>}
        <div className="actions">
          <div className="study-actions">
            <button type="button" className="button primary" aria-pressed={Boolean(viewed[selected])} disabled={recall && revealed !== selected} onClick={() => mark(selected)}><Check size={16}/>{viewed[selected] ? 'Повторено' : 'Отметить как повторённый'}</button>
            <AskAI key={selected} title="Теория баз данных" question={title}/>
          </div>
          <div className="step-buttons">
            <button className="button secondary icon-only" aria-label="Предыдущий вопрос" disabled={selected <= 1} onClick={() => go(selected - 1)}><ChevronLeft size={18}/></button>
            <button className="button secondary icon-only" aria-label="Следующий вопрос" disabled={selected >= examNotes.length} onClick={() => go(selected + 1)}><ChevronRight size={18}/></button>
          </div>
        </div>
      </article>
    </div>
  </section>
}

function LabFeedback({ result }) {
  return <div className={'feedback ' + (result.correct ? 'correct' : 'incorrect')} role="status">
    <div className="verdict">{result.correct ? <Check size={16}/> : <X size={16}/>}
      {result.correct ? 'Верно' : 'Неверно'} <span>{result.message}</span>
    </div>
    {result.explanation && <p>{result.explanation}</p>}
    {result.answer && <details><summary>Пример решения <ChevronDown size={15}/></summary><pre>{result.answer}</pre></details>}
  </div>
}

function LabQuiz({ item, done, send, label }) {
  const [choice, setChoice] = useState(null)
  const [result, setResult] = useState(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(event) {
    event.preventDefault()
    if (busy || choice === null) return
    setBusy(true); setError('')
    try { setResult(await send({ id: item.id, choice })) } catch (e) { setError(e.message) } finally { setBusy(false) }
  }
  return <form className="lab-item" onSubmit={submit}>
    <fieldset disabled={busy}>
      <legend>{item.text} {done && <Check size={16} className="solved" aria-label="Решено"/>}</legend>
      <div className="quiz-options">
        {item.options.map((option, index) => <label key={option}>
          <input type="radio" name={item.id} value={index} checked={choice === index} onChange={() => { setChoice(index); setResult(null) }}/>
          <span>{option}</span>
        </label>)}
      </div>
    </fieldset>
    <div className="study-actions">
      <button className="button secondary" disabled={busy || choice === null}>Проверить</button>
      <AskAI title={label} question={item.text} schema={item.options.map((option, i) => (i + 1) + '. ' + option).join('\n')}/>
    </div>
    {error && <p className="error" role="alert">{error}</p>}
    {result && <LabFeedback result={result}/>}
  </form>
}

function LabExercise({ task, answer, change, done, send, label }) {
  const [result, setResult] = useState(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(event) {
    event.preventDefault()
    if (busy || !answer.trim()) return
    setBusy(true); setError('')
    try { setResult(await send({ id: task.id, answer })) } catch (e) { setError(e.message) } finally { setBusy(false) }
  }
  return <form className="lab-item" onSubmit={submit}>
    <h3>{task.title} {done && <Check size={16} className="solved" aria-label="Решено"/>}</h3>
    <p>{task.prompt}</p>
    <details className="data-reference" open><summary>Схема и начальные данные <ChevronDown size={16}/></summary><pre>{task.schema}</pre></details>
    <label className="field-label">Ваш SQL
      <textarea rows={5} value={answer} maxLength={8000} spellCheck={false} readOnly={busy} placeholder="Введите команды PostgreSQL"
        onChange={event => { change(event.target.value); setResult(null); setError('') }}/>
    </label>
    <div className="study-actions">
      <button className="button primary" disabled={busy || !answer.trim()}>{busy ? 'Проверяем…' : 'Проверить SQL'} <Check size={16}/></button>
      <AskAI title={label} question={task.prompt} schema={task.schema} answer={answer} feedback={result?.message}/>
    </div>
    {error && <p className="error" role="alert">{error}</p>}
    {result && <LabFeedback result={result}/>}
  </form>
}

export function LabHub({ number, chooseLab, variant, selectVariant, attempts, setAttempts, request }) {
  const [catalog, setCatalog] = useState(null)
  const [sheet, setSheet] = useState(null)
  const [error, setError] = useState('')
  const [round, setRound] = useState(1)
  const activeRound = number === 1 ? 1 : round
  const key = [number, number === 1 ? 1 : variant, activeRound].join(':')
  useEffect(() => {
    let active = true
    request('labs').then(value => { if (active) setCatalog(value) }).catch(e => { if (active) setError(e.message) })
    return () => { active = false }
  }, [request])
  useEffect(() => {
    let active = true
    setError('')
    request('labs/' + number + '?variant=' + variant + '&round=' + activeRound)
      .then(value => { if (active) setSheet({ key, value }) })
      .catch(e => { if (active) setError(e.message) })
    return () => { active = false }
  }, [number, variant, activeRound, key, request])
  const data = sheet?.key === key ? sheet.value : null
  const stored = attempts[key] ?? {}
  const checks = stored.checks ?? {}
  const drafts = stored.drafts ?? {}
  const total = data ? data.lab.quiz.length + data.tasks.length : 0
  const solved = Object.values(checks).filter(Boolean).length
  function save(update) {
    setAttempts(previous => ({ ...previous, [key]: update(previous[key] ?? {}) }))
  }
  async function send(input) {
    const result = await request('lab-check', { number, variant, round: activeRound, ...input })
    if (result.correct) {
      const exercise = (input.choice === undefined ? 'sql-' : 'quiz-') + input.id
      save(current => {
        const next = { ...current.checks, [exercise]: true }
        return { ...current, checks: next, complete: total > 0 && Object.keys(next).length === total }
      })
    }
    return result
  }
  return <>
    <header className="page-heading"><h1>Лабораторные</h1><p>Подготовка по методичкам PostgreSQL.</p></header>
    {catalog && <div className="panel lab-settings">
      <div className="tabs lab-tabs" aria-label="Лабораторные работы">
        {catalog.labs.map(lab => <button key={lab.number} aria-pressed={number === lab.number} onClick={() => { chooseLab(lab.number); setRound(1) }}>ЛР {lab.number}
          {labIsComplete(attempts, lab.number, variant) && <Check size={15} className="solved"/>}
        </button>)}
      </div>
      {number !== 1 && <div className="lab-selects">
        <label>Мой вариант
          <select value={variant} onChange={event => { selectVariant(Number(event.target.value)); setRound(1) }}>
            {catalog.variants.map(item => <option key={item.number} value={item.number}>{item.number}. {item.title}</option>)}
          </select>
        </label>
        <label>Тренировочный комплект
          <select value={round} onChange={event => setRound(Number(event.target.value))}>
            {Array.from({ length: catalog.rounds }, (_, n) => <option key={n} value={n + 1}>Комплект {n + 1}</option>)}
          </select>
        </label>
      </div>}
    </div>}
    {error && <p className="error" role="alert">{error}</p>}
    {!data && !error && <p role="status">Загружаем лабораторную…</p>}
    {data && <article className="panel task lab-paper" key={key}>
      <div className="task-top"><span className="topic-label">ЛР {number}</span><span>{solved}/{total} решено</span></div>
      <h2>{data.lab.title}</h2><p>{data.lab.theory}</p>
      <div className="lab-meter"><progress value={solved} max={total} aria-label="Прогресс лабораторной"/>{stored.complete && <span className="solved"><Check size={16}/> Лабораторная пройдена</span>}</div>
      <h3 className="lab-section">Проверка теории</h3>
      {data.lab.quiz.map(item => <LabQuiz key={item.id} item={item} done={checks['quiz-' + item.id]} send={send} label={data.lab.title}/>)}
      {data.tasks.length > 0 && <h3 className="lab-section">Практика SQL</h3>}
      {data.tasks.map(task => <LabExercise key={task.id} task={task} send={send} done={checks['sql-' + task.id]}
        answer={drafts[task.id] ?? ''} label={data.lab.title} change={value => save(current => ({ ...current, drafts: { ...current.drafts, [task.id]: value } }))}/>)}
    </article>}
  </>
}

export function Celebration({ event, clear }) {
  const canvas = useRef(null)
  useEffect(() => {
    if (!event) return
    const timeout = setTimeout(clear, 3500)
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return () => clearTimeout(timeout)
    const element = canvas.current
    const context = element.getContext('2d')
    const width = element.width = window.innerWidth
    const height = element.height = window.innerHeight
    const colors = ['#d6ef8d', '#567e46', '#f4c27a', '#8ccdc0', '#db9fae']
    const bits = Array.from({ length: 68 }, (_, index) => ({
      x: width / 2 + (Math.random() - .5) * 55, y: height * .18, vx: (Math.random() - .5) * 15,
      vy: -2 - Math.random() * 6, spin: Math.random() * .28 - .14, angle: Math.random() * 6, color: colors[index % colors.length],
    }))
    let frame
    const start = performance.now()
    const draw = now => {
      context.clearRect(0, 0, width, height)
      context.globalAlpha = Math.max(0, Math.min(1, (2200 - (now - start)) / 500))
      for (const bit of bits) {
        bit.x += bit.vx; bit.y += bit.vy; bit.vy += .16; bit.angle += bit.spin
        context.save()
        context.translate(bit.x, bit.y)
        context.rotate(bit.angle)
        context.fillStyle = bit.color
        context.fillRect(-3, -5, 6, 10)
        context.restore()
      }
      if (now - start < 2200) frame = requestAnimationFrame(draw)
    }
    if (context) frame = requestAnimationFrame(draw)
    return () => { clearTimeout(timeout); cancelAnimationFrame(frame) }
  }, [event, clear])
  return event && <div className="celebration" role="status">
    <canvas aria-hidden="true" ref={canvas}/>
    <div><PartyPopper size={22}/><span>{event}</span><button type="button" className="button secondary icon-only" aria-label="Скрыть уведомление" onClick={clear}><X size={16}/></button></div>
  </div>
}
