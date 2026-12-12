import { useEffectEvent, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react"
import type { ReactNode } from "react"
import {
  ArrowUp,
  ChevronRight,
  FolderClosed,
  History,
  Info,
  ShieldCheck,
  Sparkles,
} from "lucide-react"
import { type Project, type Session, disabledReason } from "./api"
import { Confirm, Logo } from "./shared"
import { Orbit, samples } from "./illustration"

// The exported HTML can be visible before Next.js has attached the click handlers.
const subscribe = () => () => {}
const interactive = () => true
const staticHTML = () => false

export function focusInput() {
  requestAnimationFrame(() => {
    document.getElementById("ask")?.focus()
  })
}
export type ComposerProps = {
  value: string
  update: (v: string) => void
  send: () => void
  quota: () => void
  session: Session | null
  locked: boolean
  active?: boolean
  historical?: boolean
  home?: boolean
  clarify?: boolean
}
export function Composer({
  value,
  update,
  send,
  quota,
  home,
  active,
  historical,
  locked,
  session,
  clarify,
}: ComposerProps) {
  const [attempt, setAttempt] = useState(false)
  const composing = useRef(false)
  const input = useRef<HTMLTextAreaElement>(null)
  const adoptFirstDraft = useEffectEvent(() => {
    // A paste into the static textarea predates React's change listener.
    const typed = input.current?.value
    if (home && !value && typed) update(typed)
  })
  useLayoutEffect(() => {
    adoptFirstDraft()
  }, [])
  const size = Array.from(value.trim()).length
  const message =
    size > 2000
      ? `已输入 ${size} 字，请精简到 2,000 字内。`
      : !size && (attempt || !!value)
        ? "先写下你想做的事情。"
        : ""
  const disabled = locked || !!active || historical || !session || !!disabledReason(session)
  function submit() {
    if (disabled) return
    if (!size || size > 2000) {
      setAttempt(true)
      focusInput()
      return
    }
    setAttempt(false)
    send()
  }
  const hint = home
    ? "想做什么？比如“输入票面和登记金额，帮我算出相差多少”"
    : historical
      ? "回到当前版本后可发送修改"
      : active
        ? "可以先写下下一步想法…"
        : clarify
          ? "在这里补充规则，接着做"
          : "想改哪里？只描述变化就好"
  return (
    <>
      <div className="composer">
        <textarea
          id="ask"
          ref={input}
          rows={3}
          value={value}
          onChange={(e) => {
            update(e.target.value)
            setAttempt(false)
          }}
          aria-label={home ? "描述应用需求" : "描述修改需求"}
          aria-invalid={!!message}
          aria-describedby="inputHelp inputError"
          placeholder={hint}
          onCompositionStart={() => {
            composing.current = true
          }}
          onCompositionEnd={() => {
            composing.current = false
          }}
          onKeyDown={(e) => {
            if (
              e.key === "Enter" &&
              !e.shiftKey &&
              !e.nativeEvent.isComposing &&
              !composing.current &&
              e.keyCode !== 229
            ) {
              e.preventDefault()
              if (!e.repeat) submit()
            }
          }}
        />
        <div id="inputError" className="errorText" role="alert" hidden={!message}>
          {message}
        </div>
        <div className="composer-foot">
          <button className="quota" title="查看生成次数说明" onClick={quota} disabled={!session}>
            <Sparkles className="ico" />
            可用 <strong>{session?.quota.remaining ?? "…"}</strong> 次 <Info className="ico" />
          </button>
          <button className="primary" disabled={disabled} onClick={submit}>
            {active ? "生成中" : home ? "生成应用" : "发送"}
            {active ? <span className="spinner" /> : <ArrowUp className="ico" />}
          </button>
        </div>
      </div>
      <div className="hint" id="inputHelp">
        <ShieldCheck className="ico" />
        {home ? "需求发送至 DeepSeek，请勿填写隐私信息" : "使用 DeepSeek 生成，请核对实际结果"}
      </div>
    </>
  )
}

export function Home({
  composer,
  projects,
  open,
  menu,
  notice,
}: {
  composer: ComposerProps
  projects: Project[]
  open: (id: string) => void
  menu: () => void
  notice?: ReactNode
}) {
  const [work, setWork] = useState(false)
  const [replacement, setReplacement] = useState("")
  const canPick = useSyncExternalStore(subscribe, interactive, staticHTML)
  const shown = work ? samples.slice(3) : samples.slice(0, 3)
  function pick(prompt: string) {
    if (
      composer.value.trim() &&
      composer.value !== prompt &&
      !samples.some((s) => s.prompt === composer.value)
    )
      setReplacement(prompt)
    else {
      composer.update(prompt)
      focusInput()
    }
  }
  return (
    <section id="home">
      <header className="top">
        <Logo home={focusInput} />
        <div className="row tools">
          <button onClick={menu} disabled={!composer.session || composer.locked}>
            <FolderClosed className="ico" />
            我的项目
          </button>
        </div>
      </header>
      <div className="home-content">
        <Orbit />
        <h1>想做个什么应用？</h1>
        <p className="lead">说出你的想法，生成能直接试用的网页。</p>
        <Composer {...composer} home />
        {notice}
        <section className="examples">
          <div className="exampleHead">
            <h2>选择示例后可以修改</h2>
            <div className="categories" role="group" aria-label="示例场景">
              <button aria-pressed={!work} onClick={() => setWork(false)} disabled={!canPick}>
                日常
              </button>
              <button aria-pressed={work} onClick={() => setWork(true)} disabled={!canPick}>
                业务
              </button>
            </div>
          </div>
          <div className="suggestions">
            {shown.map((s) => (
              <button
                key={s.title}
                disabled={!canPick}
                className={"sample" + (s.prompt === composer.value ? " chosen" : "")}
                title={"填入" + s.title + "示例"}
                onClick={() => pick(s.prompt)}
              >
                <span>
                  <b>{s.title}</b>
                  <small className="sub">{s.short}</small>
                </span>
                {s.art}
              </button>
            ))}
          </div>
        </section>
        {projects[0] && (
          <button className="homeProject" onClick={() => open(projects[0].id)}>
            <History className="ico" />
            继续上次的项目<b>{projects[0].name}</b>
            <ChevronRight className="ico" />
          </button>
        )}
      </div>
      {replacement && (
        <Confirm
          title="使用示例替换草稿？"
          yes="替换草稿"
          close={() => setReplacement("")}
          accept={() => {
            composer.update(replacement)
            setReplacement("")
            focusInput()
          }}
        >
          <p>替换后可继续编辑，点“生成应用”才会发送。</p>
          <p className="example-quote">{replacement}</p>
        </Confirm>
      )}
    </section>
  )
}
