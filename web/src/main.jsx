import React, { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ArrowLeft, ArrowRight, BookOpen, Check, ChevronDown, ChevronLeft, ChevronRight,
  CircleHelp, Database, DraftingCompass, FlaskConical, GraduationCap, House, ListChecks, LogOut,
  Map, RotateCcw, Table2, Terminal, X,
} from 'lucide-react'
import { operations, topics } from './theory'
import { AskAI, Celebration, ExamReference, LabHub, StudyTrack, trackTotals } from './study'
import { milestones } from './study-content'
import { Updates } from './updates'
import './styles.css'
import './study.css'

const kinds = ['ra', 'sql', 'bcnf']
const topicIcons = { ra: DraftingCompass, sql: Terminal, bcnf: Table2 }
const navigation = [
  ['home', 'Главная', House],
  ['track', 'С нуля до автомата', Map],
  ['labs', 'Лабораторные', FlaskConical],
  ['theory', 'Теория', BookOpen],
  ['practice', 'Разбор по темам', ListChecks],
  ['exam', 'Экзамен', GraduationCap],
]

function useSaved(key, initial) {
  const [value, setValue] = useState(() => {
    try { return JSON.parse(localStorage.getItem('sqltrainer.' + key)) ?? initial }
    catch { return initial }
  })
  useEffect(() => {
    try { localStorage.setItem('sqltrainer.' + key, JSON.stringify(value)) }
    catch { /* The session remains usable when storage is disabled. */ }
  }, [key, value])
  return [value, setValue]
}

async function request(path, body) {
  const result = await fetch('/api/' + path, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!result.ok) throw new Error((await result.text()).trim() || 'Не удалось выполнить запрос.')
  return result.json()
}

function TopicTabs({ selected, onSelect }) {
  return <div className="tabs" aria-label="Темы">
    {kinds.map(kind => {
      const Icon = topicIcons[kind]
      return <button key={kind} aria-pressed={selected === kind} onClick={() => onSelect(kind)}>
        <Icon size={17} /> {topics[kind].short}
      </button>
    })}
  </div>
}

function Home({ catalog, progress, exams, navigate, selectKind }) {
  const solved = catalog.tasks.filter(t => progress[t.id]?.correct).length
  return <>
    <section className="hero">
      <div>
        <p className="hero-label"><Terminal size={16}/> SQL-ТРЕНАЖЁР</p>
        <h1>Практика по<br/>базам данных</h1>
        <p>Пишите запросы и выражения, нормализуйте схемы и готовьтесь к экзамену по билетам.</p>
        <div className="hero-actions">
          <button className="button primary" onClick={() => navigate('track')}>Открыть трек <ArrowRight size={17}/></button>
          <button className="button hero-secondary" onClick={() => navigate('practice')}>Начать практику</button>
        </div>
      </div>
      <div className="hero-grid" aria-hidden="true">
        <span className="grid-line line-one"></span><span className="grid-line line-two"></span>
        <div className="relation relation-one"><div><Table2 size={16}/> students</div><span>student_id</span><span>full_name</span><span>group_id</span></div>
        <div className="relation relation-two"><div><Table2 size={16}/> groups</div><span>group_id</span><span>faculty</span></div>
        <div className="join-symbol">⋈</div>
      </div>
    </section>
    <div className="mode-grid">
      {[
        ['theory', BookOpen, 'Теория', 'Правила, синтаксис и разобранные примеры.'],
        ['practice', ListChecks, 'Разбор по темам', 'Задания с проверкой и пояснениями.'],
        ['exam', GraduationCap, 'Экзамен', 'Три задания в каждом билете.'],
      ].map(([page, Icon, title, caption]) =>
        <button className="mode-card" key={page} onClick={() => navigate(page)}>
          <div className="mode-top"><span className="mode-icon"><Icon size={22}/></span><ArrowRight size={19}/></div>
          <strong>{title}</strong><span>{caption}</span>
        </button>
      )}
    </div>
    <section className="progress-card">
      <div className="section-head"><div><h2>Ваш прогресс</h2><p>{solved} из {catalog.tasks.length} задач решено · {Object.keys(exams).length} из {catalog.tickets.length} билетов сдано на проверку</p></div></div>
      <div className="progress-grid">
        {kinds.map(kind => {
          const all = catalog.tasks.filter(t => t.kind === kind)
          const count = all.filter(t => progress[t.id]?.correct).length
          return <button key={kind} className="progress-topic" onClick={() => selectKind(kind)}>
            <span>{topics[kind].short} <b>{count}/{all.length}</b></span>
            <progress value={count} max={all.length} aria-label={topics[kind].title}/>
          </button>
        })}
      </div>
    </section>
  </>
}

function Theory({ kind, selectKind, practice }) {
  const topic = topics[kind]
  return <>
    <PageHeading title="Теория" description="Основные правила и синтаксис для решения задач."/>
    <TopicTabs selected={kind} onSelect={selectKind}/>
    <article className="panel theory">
      <h2>{topic.title}</h2><p>{topic.description}</p>
      {topic.sections.map(([title, text, example]) => <section key={title}>
        <h3>{title}</h3><p>{text}</p>{example && <pre>{example}</pre>}
      </section>)}
      <button className="button primary" onClick={practice}>К заданиям по теме <ArrowRight size={17}/></button>
    </article>
  </>
}

function PageHeading({title, description}) {
  return <header className="page-heading"><h1>{title}</h1><p>{description}</p></header>
}

function DataReference({ dataset }) {
  const [active, setActive] = useState(0)
  const table = dataset.tables[active] ?? dataset.tables[0]
  return <details className="data-reference" open>
    <summary><Database size={16}/> Схема и учебные данные <ChevronDown size={16}/></summary>
    <div className="reference-inner">
      <div className="schema">
        {dataset.tables.map(t => <code key={t.name}><b>{t.name}</b>({t.columns.map(c => c.name).join(', ')})</code>)}
      </div>
      <details className="sample">
        <summary>Посмотреть строки учебного набора <ChevronDown size={15}/></summary>
        <div className="data-tabs">
          {dataset.tables.map((t, i) => <button key={t.name} type="button" aria-pressed={table.name === t.name} onClick={() => setActive(i)}>{t.name}</button>)}
        </div>
        <div className="data-scroll">
          <table><thead><tr>{table.columns.map(c => <th key={c.name}>{c.name}<small>{c.type}</small></th>)}</tr></thead>
          <tbody>{table.rows.map((row, i) => <tr key={i}>{row.map((v, j) => <td key={j}>{v === null ? <span className="null">NULL</span> : String(v)}</td>)}</tr>)}</tbody></table>
        </div>
      </details>
    </div>
  </details>
}

const formats = {
  sql: 'Один запрос SELECT. Порядок столбцов — как в условии, имена псевдонимов свободные.',
  ra: 'Запись π[атрибут](отношение). Для промежуточного шага используйте имя := выражение;',
  bcnf: 'Одно отношение на строку. Имена отношений и порядок атрибутов могут отличаться.',
}

function Editor({ task, answer, onChange, locked }) {
  const input = useRef(null)
  const [error,setError] = useState(false)
  function insert(template) {
    const field = input.current
    const start = field.selectionStart
    const end = field.selectionEnd
    const selected = answer.slice(start, end)
    const [before, after] = template.split('|')
    const next = answer.slice(0, start) + before + selected + after + answer.slice(end)
    if (next.length > 8000) { setError(true); return }
    setError(false)
    onChange(next)
    requestAnimationFrame(() => {
      if (!input.current) return
      field.focus()
      field.setSelectionRange(start + before.length + selected.length, start + before.length + selected.length)
    })
  }
  const placeholders = { sql: 'SELECT …', ra: 'π[атрибут](отношение)', bcnf: 'R1(a, b)\nR2(b, c)' }
  return <div className="editor">
    <label htmlFor="answer">Ваш ответ</label>
    {task.kind === 'ra' && <div className="operations" aria-label="Операции реляционной алгебры">
      {operations.map(([symbol, name, template]) => <button key={symbol} type="button" disabled={locked} title={name} aria-label={name} onMouseDown={e => e.preventDefault()} onClick={() => insert(template)}>{symbol}</button>)}
    </div>}
    <textarea id="answer" ref={input} rows={task.kind === 'bcnf' ? 7 : 6} placeholder={placeholders[task.kind]}
      value={answer} maxLength={8000} spellCheck={false} autoCapitalize="off" autoComplete="off" readOnly={locked}
      onChange={event => { setError(false); onChange(event.target.value) }}/>
    <p className="format">{error ? 'Достигнута максимальная длина ответа.' : formats[task.kind]}</p>
  </div>
}

function Feedback({ result }) {
  return <section className={'feedback ' + (result.correct ? 'correct' : 'incorrect')} role="status">
    <div className="verdict">{result.correct ? <Check size={18}/> : <X size={18}/>}
      {result.correct ? 'Верно' : 'Неверно'} <span>{result.message}</span>
    </div>
    <p>{result.explanation}</p>
    <details open={!result.correct}><summary>Пример решения <ChevronDown size={15}/></summary><pre>{result.answer}</pre></details>
  </section>
}

function TaskCard({ task, dataset, answer, onChange, result, children, locked, help }) {
  const schema = dataset
    ? dataset.tables.map(t => t.name + '(' + t.columns.map(c => c.name + ': ' + c.type).join(', ') + ')').join('\n')
    : task.attrs && 'R(' + task.attrs.join(', ') + ')\n' + task.fds.map(fd => fd.from.join(', ') + ' → ' + fd.to.join(', ')).join('\n')
  return <article className="panel task">
    <div className="task-top"><span className="topic-label">{topics[task.kind].short}</span><small>{task.source}</small></div>
    <h2>{task.title}</h2>
    <p className="prompt">{task.prompt}</p>
    {task.output && <p className="output">Столбцы результата <code>{task.output.join(', ')}</code></p>}
    {dataset && <DataReference key={dataset.id} dataset={dataset}/>}
    {task.attrs && <div className="dependency">
      <code>R({task.attrs.join(', ')})</code>
      <h3>Функциональные зависимости</h3>
      <ul>{task.fds.map(({from, to}, index) => <li key={index}><code>{from.join(', ')} → {to.join(', ')}</code></li>)}</ul>
    </div>}
    <Editor key={task.id} task={task} answer={answer} onChange={onChange} locked={locked}/>
    {children}
    {result && <Feedback key={task.id + String(result.correct)} result={result}/>}
    {help && <AskAI key={'help-' + task.id} title={task.title} question={task.prompt} schema={schema} answer={answer} feedback={result?.message}/>}
  </article>
}

function Practice({ catalog, kind, selectKind, progress, setProgress, target }) {
  const [active, setActive] = useSaved('practice-active', {})
  const [drafts, setDrafts] = useSaved('practice-drafts', {})
  const [review, setReview] = useState(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [onlyErrors, setOnlyErrors] = useState(false)
  useEffect(() => {
    if (target) setActive(old => ({ ...old, [target.kind]: target.id }))
  }, [target, setActive])
  const all = catalog.tasks.filter(t => t.kind === kind)
  const tasks = onlyErrors ? all.filter(t => progress[t.id] && !progress[t.id].lastCorrect) : all
  const task = tasks.find(t => t.id === active[kind]) ?? tasks[0]
  const position = tasks.indexOf(task)
  const answer = drafts[task?.id] ?? ''
  function move(id) {
    setActive(old => ({ ...old, [kind]: id }))
    setReview(null)
    setError('')
  }
  async function check(event) {
    event.preventDefault()
    if (pending || !task || !answer.trim()) return
    setPending(true)
    setError('')
    try {
      const result = await request('check', { id: task.id, answer })
      setReview(result)
      setProgress(previous => ({ ...previous, [task.id]: {
        correct: result.correct || Boolean(previous[task.id]?.correct),
        lastCorrect: result.correct,
      }}))
    } catch (e) { setError(e.message) }
    finally { setPending(false) }
  }
  return <>
    <PageHeading title="Разбор по темам" description="Выберите тему, решите задачу и разберите ответ."/>
    <TopicTabs selected={kind} onSelect={next => { selectKind(next); setReview(null); setError('') }}/>
    <div className="practice-layout">
      <aside className="panel task-list">
        <div className="list-heading"><h2>Задания</h2><span>{all.filter(t => progress[t.id]?.correct).length}/{all.length}</span></div>
        <label className="error-filter"><input type="checkbox" checked={onlyErrors} onChange={e => setOnlyErrors(e.target.checked)}/> Последние ошибки</label>
        <div className="task-links">
          {tasks.map((item, index) => <button key={item.id} aria-current={item.id === task?.id ? 'true' : undefined} onClick={() => move(item.id)}>
            <span className="task-index">{index + 1}</span><span>{item.title}</span>
            {progress[item.id]?.lastCorrect ? <Check className="solved" size={16}/> : progress[item.id] ? <X className="unsolved" size={16}/> : <span/>}
          </button>)}
          {!tasks.length && <p>Ошибок по этой теме пока нет.</p>}
        </div>
      </aside>
      {task ? <form onSubmit={check}>
        <TaskCard task={task} dataset={catalog.datasets.find(x => x.id === task.dataset)} answer={answer}
          onChange={value => { setDrafts(old => ({ ...old, [task.id]: value })); setReview(null); setError('') }}
          result={review?.id === task.id ? review : null} locked={pending} help>
          {error && <p className="error" role="alert">{error}</p>}
          <div className="actions">
            <button type="submit" className="button primary" disabled={pending || !answer.trim()}>{pending ? 'Проверяем…' : 'Проверить ответ'} <Check size={17}/></button>
            <div className="step-buttons">
              <button type="button" className="button secondary icon-only" aria-label="Предыдущее задание" disabled={position <= 0} onClick={() => move(tasks[position - 1].id)}><ChevronLeft size={18}/></button>
              <button type="button" className="button secondary icon-only" aria-label="Следующее задание" disabled={position >= tasks.length - 1} onClick={() => move(tasks[position + 1].id)}><ChevronRight size={18}/></button>
            </div>
          </div>
        </TaskCard>
      </form> : <div className="panel empty"><CircleHelp size={25}/><h2>Нет заданий для разбора</h2><button className="button secondary" onClick={() => setOnlyErrors(false)}>Показать все задания</button></div>}
    </div>
  </>
}

function Exam({ catalog, exams, setExams, setProgress, control = false, startAt }) {
  const [active, setActive] = useSaved(control ? 'control-active' : 'exam-active', 0)
  const [saved, setSaved] = useSaved(control ? 'control-draft' : 'exam-draft', {})
  const [step, setStep] = useState(0)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const tickets = control ? catalog.controls : catalog.tickets
  useEffect(() => { if (startAt) setActive(startAt) }, [startAt, setActive])
  const ticket = tickets.find(t => t.number === active)
  const results = ticket ? exams[ticket.number]?.results : null
  const answers = ticket ? saved[ticket.number] ?? {} : {}
  const tasks = ticket?.tasks.map(id => catalog.tasks.find(t => t.id === id)) ?? []
  const task = tasks[step]
  const correct = results?.filter(r => r.correct).length ?? 0

  function start(number) { setActive(number); setStep(0); setError('') }
  function restart() {
    setExams(old => {
      if (control) return { ...old, [active]: { best: old[active]?.best } }
      const next = { ...old }
      delete next[active]
      return next
    })
    setSaved(old => ({ ...old, [active]: {} }))
    setStep(0)
  }
  async function finish() {
    if (pending || !ticket || results) return
    if (tasks.some(t => !answers[t.id]?.trim()) && !window.confirm('Есть пустые ответы. Завершить попытку?')) return
    setPending(true)
    setError('')
    try {
      const result = await request(control ? 'control' : 'exam', {
        number: ticket.number,
        answers: tasks.map(t => ({ id: t.id, answer: answers[t.id] ?? '' })),
      })
      const score = result.filter(r => r.correct).length
      setExams(old => ({ ...old, [ticket.number]: { results: result, best: Math.max(old[ticket.number]?.best ?? 0, score) } }))
      setProgress(old => {
        const next = { ...old }
        result.forEach(r => { next[r.id] = { correct: r.correct || Boolean(next[r.id]?.correct), lastCorrect: r.correct } })
        return next
      })
    } catch (e) { setError(e.message) }
    finally { setPending(false) }
  }

  if (!ticket) return <>
    <PageHeading title={control ? "Пробные контрольные" : "Экзамен"} description={control ? 'В каждой контрольной 10 задач, из них 9 по реляционной алгебре. Разбор доступен после сдачи.' : 'В каждом билете по одному заданию на алгебру, PostgreSQL и НФБК. Результаты появятся после сдачи билета.'}/>
    <div className="panel tickets">
      <div className="list-heading"><h2>{control ? 'Выберите контрольную' : 'Выберите билет'}</h2>
        {!control && <button className="button secondary" onClick={() => {
          const remaining = tickets.filter(t => !exams[t.number]?.results)
          const pool = remaining.length ? remaining : tickets
          start(pool[Math.floor(Math.random() * pool.length)].number)
        }}>Случайный билет <ArrowRight size={16}/></button>}
      </div>
      <div className="ticket-grid">
        {tickets.map(t => <button key={t.number} onClick={() => start(t.number)}>
          <span>{control ? 'Контрольная' : 'Билет'} {t.number}</span>
          <small>{exams[t.number]?.results ? exams[t.number].results.filter(r => r.correct).length + ' из ' + t.tasks.length + ' верно' : saved[t.number] && Object.values(saved[t.number]).some(v => v.trim()) ? 'Есть черновик' : (control ? '10 заданий' : '3 задания')}</small>
        </button>)}
      </div>
    </div>
  </>

  return <>
    <button className="back" onClick={() => start(0)} disabled={pending}><ArrowLeft size={17}/> {control ? 'Все контрольные' : 'Все билеты'}</button>
    <PageHeading title={(control ? 'Контрольная ' : 'Билет ') + active} description={results ? 'Верных ответов: ' + correct + ' из ' + tasks.length + '.' : 'Заполните ответы. После сдачи появятся оценка и разбор.'}/>
    <div className="exam-nav">
      <div className="tabs" aria-label="Задания билета">
        {tasks.map((t, index) => {
          const Icon = topicIcons[t.kind]
          return <button key={t.id} disabled={pending} aria-pressed={index === step} title={t.title} aria-label={control ? 'Задание ' + (index + 1) + '. ' + topics[t.kind].short : undefined} onClick={() => setStep(index)}>
            <Icon size={16}/>{control ? index + 1 : topics[t.kind].short}
            {results ? results[index].correct ? <Check className="solved" size={15}/> : <X className="unsolved" size={15}/> : answers[t.id]?.trim() ? <Check size={14}/> : null}
          </button>
        })}
      </div>
      {results && <button className="button secondary" onClick={() => { if (window.confirm('Начать комплект заново?')) restart() }}><RotateCcw size={16}/> Пройти заново</button>}
    </div>
    <TaskCard task={task} dataset={catalog.datasets.find(d => d.id === task.dataset)} answer={answers[task.id] ?? ''}
      onChange={value => setSaved(old => ({ ...old, [ticket.number]: { ...old[ticket.number], [task.id]: value } }))}
      locked={Boolean(results) || pending} result={results?.[step]} help={Boolean(results)}>
      {error && <p className="error" role="alert">{error}</p>}
      {!results && <div className="actions">
        {step < tasks.length - 1 && <button className="button secondary" disabled={pending} onClick={() => setStep(step + 1)}>Следующее задание <ArrowRight size={17}/></button>}
        <button className="button primary" disabled={pending} onClick={finish}>{pending ? 'Проверяем…' : control ? 'Сдать контрольную' : 'Сдать билет'} <Check size={17}/></button>
      </div>}
    </TaskCard>
  </>
}

function App() {
  const [catalog, setCatalog] = useState(null)
  const [page, setPage] = useState('home')
  const [kind, setKind] = useState('ra')
  const [practiceTarget, setPracticeTarget] = useState(null)
  const [progress, setProgress] = useSaved('progress', {})
  const [exams, setExams] = useSaved('exams', {})
  const [controls, setControls] = useSaved('controls', {})
  const [controlStart, setControlStart] = useState(0)
  const [variant, setVariant] = useSaved('lab-variant', 1)
  const [attempts, setAttempts] = useSaved('lab-attempts', {})
  const [labNumber, setLabNumber] = useSaved('lab-number', 1)
  const [viewed, setViewed] = useSaved('reference-viewed', {})
  const [note, setNote] = useSaved('reference-note', 1)
  const [reference, setReference] = useState(false)
  const [celebrated, setCelebrated] = useSaved('track-milestones', [])
  const [celebration, setCelebration] = useState('')
  const [error, setError] = useState('')
  const [closed, setClosed] = useState(false)
  const totals = trackTotals({ attempts, variant, viewed, progress, controls })
  const previous = useRef({ attempts, percent: totals.percent })
  const clearCelebration = useCallback(() => setCelebration(''), [])
  useEffect(() => { request('catalog').then(setCatalog).catch(e => setError(e.message)) }, [])
  useEffect(() => {
    const old = previous.current
    previous.current = { attempts, percent: totals.percent }
    const first = Object.keys(attempts).find(key => attempts[key].complete &&
      !Object.keys(old.attempts).some(earlier => old.attempts[earlier].complete && earlier.split(':').slice(0, 2).join(':') === key.split(':').slice(0, 2).join(':')))
    const reached = milestones.filter(value => old.percent < value && value <= totals.percent && !celebrated.includes(value))
    if (reached.length) setCelebrated(values => [...new Set([...values, ...reached])])
    const messages = []
    if (first) messages.push('ЛР ' + first.split(':')[0] + ' пройдена!')
    if (reached.length) messages.push('Пройдено ' + reached.at(-1) + '% трека!')
    if (messages.length) setCelebration(messages.join(' '))
  }, [attempts, totals.percent, celebrated, setCelebrated])
  function navigate(next) {
    if (next === 'practice') setPracticeTarget(null)
    setPage(next)
    window.scrollTo({ top: 0 })
  }
  async function close() {
    if (!window.confirm('Завершить работу тренажёра?')) return
    try { await request('exit', {}); setClosed(true) }
    catch (e) { setError(e.message) }
  }
  return <div className="app-shell">
    <aside className="sidebar">
      <button type="button" className="brand" onClick={() => navigate('home')}><span><Database size={22}/></span> SQL Тренажёр</button>
      <nav aria-label="Главное меню">
        {navigation.map(([id, label, Icon]) => <button key={id} aria-current={page === id ? 'page' : undefined} disabled={closed} onClick={() => navigate(id)}>
          <Icon size={18}/> {label}
        </button>)}
        <button aria-current={page === 'control' ? 'page' : undefined} disabled={closed} onClick={() => { setControlStart(0); navigate('control') }}>
          <ListChecks size={18}/> Контрольные
        </button>
      </nav>
      <div className="sidebar-footer">
        {!closed && catalog && <Updates request={request}/>}
        <button className="exit" onClick={close} disabled={closed || !catalog}><LogOut size={17}/> Завершить работу</button>
      </div>
    </aside>
    <main>
      {closed ? <div className="panel empty"><Check size={28}/><h1>Тренажёр закрыт</h1><p>Эту вкладку браузера можно закрыть.</p></div> : <>
        {error && <p className="error" role="alert">{error}</p>}
        {!catalog && !error && <p role="status">Загружаем задания…</p>}
        {catalog && page === 'home' && <Home catalog={catalog} progress={progress} exams={exams} navigate={navigate} selectKind={next => { setKind(next); navigate('practice') }}/>}
        {catalog && page === 'track' && <StudyTrack catalog={catalog} variant={variant} totals={totals} attempts={attempts} viewed={viewed} progress={progress} controls={controls}
          openLab={number => { setLabNumber(number); navigate('labs') }}
          openTheory={number => { setNote(number); setReference(true); navigate('theory') }}
          openPractice={task => { navigate('practice'); setKind(task.kind); setPracticeTarget(task) }}
          openControl={number => { setControlStart(number); navigate('control') }}/>}
        {catalog && page === 'labs' && <LabHub number={labNumber} chooseLab={setLabNumber} variant={variant} selectVariant={setVariant} attempts={attempts} setAttempts={setAttempts} request={request}/>}
        {catalog && page === 'theory' && <>
          <div className="tabs" aria-label="Разделы теории">
            <button aria-pressed={!reference} onClick={() => setReference(false)}>Правила и синтаксис</button>
            <button aria-pressed={reference} onClick={() => setReference(true)}>Конспект Логановой</button>
          </div>
          {reference
            ? <ExamReference selected={note} select={setNote} viewed={viewed} mark={number => setViewed(old => ({ ...old, [number]: !old[number] }))}/>
            : <Theory kind={kind} selectKind={setKind} practice={() => navigate('practice')}/>}
        </>}
        {catalog && page === 'practice' && <Practice catalog={catalog} kind={kind} selectKind={setKind} progress={progress} setProgress={setProgress} target={practiceTarget}/>}
        {catalog && page === 'exam' && <Exam catalog={catalog} exams={exams} setExams={setExams} setProgress={setProgress}/>}
        {catalog && page === 'control' && <Exam key={'control-' + controlStart} control startAt={controlStart} catalog={catalog} exams={controls} setExams={setControls} setProgress={setProgress}/>}
      </>}
    </main>
    {!closed && <Celebration event={celebration} clear={clearCelebration}/>}
  </div>
}

createRoot(document.getElementById('root')).render(<App/>)
