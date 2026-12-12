import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react"
import {
  api,
  type Detail,
  type Project,
  type Run,
  type Version,
  type Session,
  type Operation,
  ServiceError,
  disabledReason,
} from "./api"
import type { Tab } from "./shared"

type Notice = {
  text: string
  action?: "boot" | "refresh" | "check" | "retry" | "version" | "session"
  id?: string
}
export type Modal = "projects" | "quota" | "history" | "restore" | "download" | null
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
function projectFromURL() {
  const id = new URLSearchParams(location.search).get("project")
  return id && uuid.test(id) ? id : ""
}
function url(id: string, replace = false) {
  if (projectFromURL() === id) return
  const path = id ? "/?project=" + id : "/"
  if (replace) window.history.replaceState(null, "", path)
  else window.history.pushState(null, "", path)
}
function errorOf(err: unknown) {
  return err instanceof ServiceError ? err : new ServiceError(0, "NETWORK", "网络异常，请检查连接。")
}
const emptyProject = (p: Project): Detail => ({ project: p, runs: [], versions: [], activeRunId: null })
const first = (p: Project, list: Project[]) => [p, ...list.filter((v) => v.id !== p.id)]

export function useWorkspace() {
  const [session, setSession] = useState<Session | null>(null)
  const [projects, setProjects] = useState<Project[]>([])
  const [detail, setDetail] = useState<Detail>()
  const [file, setFile] = useState<Version>()
  const [selected, setSelected] = useState(0)
  const [loading, setLoading] = useState(false)
  const [tab, setTab] = useState<Tab>("chat")
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [locked, setLocked] = useState(false)
  const [modal, setModal] = useState<Modal>(null)
  const [notice, setNotice] = useState<Notice>()
  const [pending, setPending] = useState<Operation>()
  const [announcement, announce] = useState("")
  const seq = useRef(0),
    fileSeq = useRef(0),
    command = useRef(false)
  const id = detail?.project.id || ""
  const current = detail?.project.currentVersion || 0
  const activeId = detail?.activeRunId
  const active = detail?.runs.find((r) => r.id === activeId)
  const draft = drafts[id] || ""
  const historical = selected > 0 && selected !== current
  const blocked = disabledReason(session)
  const update = (value: string) => setDrafts((old) => ({ ...old, [id]: value }))
  const close = () => setModal(null)

  const expire = useCallback(() => {
    seq.current++
    fileSeq.current++
    setFile(undefined)
    setProjects([])
    setDetail(undefined)
    setDrafts({})
    setSession(null)
    setPending(undefined)
    setModal(null)
    setLocked(false)
    command.current = false
    setNotice({ text: "浏览器身份已过期。重新进入后会使用新身份，原项目不会转移。", action: "boot" })
    url("", true)
  }, [])

  const refreshSession = useCallback(async () => {
    const identity = session?.expiresAt
    const request = seq.current
    try {
      const s = await api.session()
      if (request !== seq.current) return
      if (identity && (s.newVisitor || s.expiresAt !== identity)) {
        expire()
        return
      }
      setSession(s)
    } catch (e) {
      if (request === seq.current && errorOf(e).status === 401) expire()
    }
  }, [session?.expiresAt, expire])
  const view = useCallback(
    async (projectId: string, n: number, show = true) => {
      const nonce = ++fileSeq.current
      setSelected(n)
      setLoading(n > 0)
      setFile(undefined)
      if (show) setTab("eye")
      if (n === 0) return
      try {
        const v = await api.version(projectId, n)
        if (nonce !== fileSeq.current) return
        if (v.number !== n || v.projectId !== projectId) throw new Error()
        setFile(v)
        setNotice((old) => (old?.action === "version" ? undefined : old))
      } catch (e) {
        if (nonce !== fileSeq.current) return
        if (errorOf(e).status === 401) {
          expire()
          return
        }
        setNotice({ text: "版本加载失败，作品仍保存在工作台。", action: "version" })
      } finally {
        if (nonce === fileSeq.current) setLoading(false)
      }
    },
    [expire],
  )

  const display = useCallback(
    (d: Detail, changeURL = true, preferChat = false) => {
      if (changeURL) url(d.project.id)
      setDetail(d)
      setProjects((list) =>
        list.some((p) => p.id === d.project.id)
          ? list.map((p) => (p.id === d.project.id ? d.project : p))
          : first(d.project, list),
      )
      setTab(preferChat || d.activeRunId || !d.project.currentVersion ? "chat" : "eye")
      void view(d.project.id, d.project.currentVersion, false)
      setModal(null)
      setPending(undefined)
      setNotice(undefined)
    },
    [view],
  )

  const navigate = useCallback(
    async (target: string, init = false, pop = false) => {
      if (command.current) {
        url(id, true)
        return
      }
      const q = ++seq.current
      ++fileSeq.current
      setModal(null)
      setLocked(true)
      setNotice(undefined)
      setPending(undefined)
      if (!pop && !init) url(target)
      if (!target) {
        setFile(undefined)
        setSelected(0)
        setDetail(undefined)
        setTab("chat")
        setLoading(false)
        window.scrollTo(0, 0)
      }
      try {
        if (init) {
          const s = await api.session()
          if (q !== seq.current) return
          setSession(s)
        }
        const [list, d] = await Promise.all([
          api.projects(),
          target ? api.detail(target) : Promise.resolve(null),
        ])
        if (q !== seq.current) return
        setProjects(list.items)
        if (d) display(d, false)
      } catch (e) {
        if (q !== seq.current) return
        const err = errorOf(e)
        if (err.status === 401) {
          expire()
          return
        }
        if (err.status === 404) {
          url("", true)
          setFile(undefined)
          setDetail(undefined)
          setSelected(0)
        }
        setNotice({
          text: err.status === 404 ? "当前浏览器没有这个项目。请在创建时使用的浏览器中打开。" : err.message,
          action: err.status === 404 ? undefined : init ? "boot" : "refresh",
        })
      } finally {
        if (q === seq.current) setLocked(false)
      }
    },
    [display, id, expire],
  )

  const start = useEffectEvent(() => {
    void navigate(projectFromURL(), true, true)
  })
  const back = useEffectEvent(() => {
    void navigate(projectFromURL(), false, true)
  })
  const refocus = useEffectEvent(() => {
    if (document.hidden || command.current || !session) return
    void refreshSession()
    if (!id || pending || activeId) return
    const q = seq.current
    void api
      .detail(id)
      .then((d) => {
        if (q !== seq.current || command.current) return
        if (
          d.project.currentVersion !== current ||
          d.activeRunId !== activeId ||
          d.runs.length !== detail?.runs.length
        )
          display(d, false, true)
      })
      .catch((e) => {
        if (q === seq.current && errorOf(e).status === 401) expire()
      })
  })
  useEffect(() => {
    const initial = window.setTimeout(() => start(), 0)
    const onBack = () => back(),
      onVisible = () => refocus()
    window.addEventListener("popstate", onBack)
    document.addEventListener("visibilitychange", onVisible)
    return () => {
      clearTimeout(initial)
      window.removeEventListener("popstate", onBack)
      document.removeEventListener("visibilitychange", onVisible)
    }
  }, [])
  useEffect(() => {
    if (!session) return
    const tick = setInterval(() => {
      if (Date.now() >= Date.parse(session.expiresAt)) expire()
      else if (Date.now() >= Date.parse(session.quota.resetsAt) && !document.hidden) void refreshSession()
    }, 15000)
    return () => clearInterval(tick)
  }, [session, expire, refreshSession])
  useEffect(() => {
    if (!id || !activeId) return
    let stopped = false,
      timer: number | undefined
    const project = id,
      rid = activeId
    const q = seq.current
    async function poll() {
      if (stopped || q !== seq.current) return
      try {
        const run = await api.run(project, rid)
        if (stopped || q !== seq.current || run.projectId !== project) return
        if (!run.finishedAt) {
          setDetail((prev) =>
            prev?.activeRunId === rid
              ? { ...prev, runs: prev.runs.map((r) => (r.id === rid ? run : r)) }
              : prev,
          )
          setNotice((prev) => (prev?.action === "session" ? undefined : prev))
        } else {
          const d = await api.detail(project)
          if (stopped || q !== seq.current) return
          setDetail(d)
          setProjects((list) => first(d.project, list))
          setNotice(undefined)
          if (run.status === "saved") {
            announce(`已保存 v${d.project.currentVersion}，请在预览里核对结果。`)
            void view(project, d.project.currentVersion)
          } else {
            setTab("chat")
            announce(run.brief?.message || "任务未完成，请查看对话。")
          }
          void refreshSession()
          return
        }
      } catch (e) {
        if (stopped || q !== seq.current) return
        if (errorOf(e).status === 401) {
          expire()
          return
        }
        setNotice({ text: "进度连接暂时中断，正在查询原任务。请勿重复发送。", action: "session" })
      }
      if (!stopped) timer = window.setTimeout(poll, 1500)
    }
    timer = window.setTimeout(poll, 800)
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [id, activeId, expire, refreshSession, view])

  function acknowledge(op: Extract<Operation, { kind: "generate" }>, run: Run) {
    setPending(undefined)
    setNotice(undefined)
    setDrafts((old) => (old[op.projectId]?.trim() === op.prompt ? { ...old, [op.projectId]: "" } : old))
    setDetail((prev) =>
      prev?.project.id === op.projectId
        ? {
            ...prev,
            runs: [...prev.runs.filter((r) => r.id !== run.id), run],
            activeRunId: run.id,
          }
        : prev,
    )
    setTab("chat")
    setSession((s) =>
      s ? { ...s, quota: { ...s.quota, remaining: Math.max(0, s.quota.remaining - 1) } } : null,
    )
    announce("已收到需求，可以继续写下一条。")
  }
  function beginProject(p: Project, prompt: string) {
    display(emptyProject(p), true, true)
    setDrafts((old) => ({ ...old, "": old[""]?.trim() === prompt ? "" : old[""], [p.id]: prompt }))
    setProjects((list) => first(p, list))
  }
  async function execute(operation: Operation) {
    if (command.current) return
    command.current = true
    setLocked(true)
    setNotice(undefined)
    close()
    const q = seq.current
    let op = operation
    try {
      if (op.kind === "create") {
        const p = await api.create(op.requestId, op.prompt)
        if (q !== seq.current) return
        beginProject(p, op.prompt)
        op = { kind: "generate", projectId: p.id, requestId: op.runId, baseVersion: 0, prompt: op.prompt }
      }
      if (op.kind === "generate") {
        const run = await api.submit(op.projectId, op.requestId, op.baseVersion, op.prompt)
        if (q === seq.current) acknowledge(op, run)
      } else {
        await api.restore(op.projectId, op.requestId, op.baseVersion, op.targetVersion)
        const d = await api.detail(op.projectId)
        if (q !== seq.current) return
        display(d, false)
        announce(`已恢复并另存为 v${d.project.currentVersion}。`)
      }
    } catch (e) {
      if (q !== seq.current) return
      const err = errorOf(e)
      if (err.status === 401) {
        expire()
        return
      }
      if (!err.status || err.status >= 500) {
        setPending(op)
        setNotice({
          text: "没有收到完整回执。先查找原来的操作，避免重复提交。",
          action: "check",
          id: op.requestId,
        })
      } else {
        setPending(undefined)
        setNotice({ text: err.message, action: err.status === 409 ? "refresh" : undefined, id: err.id })
        void refreshSession()
      }
    } finally {
      command.current = false
      setLocked(false)
    }
  }
  async function reconcile() {
    const op = pending
    if (!op || command.current) return
    setLocked(true)
    command.current = true
    const q = seq.current
    try {
      if (op.kind === "create") {
        const ps = await api.projects()
        if (q !== seq.current) return
        const p = ps.items.find((p) => p.createRequestId === op.requestId)
        if (p) {
          beginProject(p, op.prompt)
          setNotice({ text: "已找到项目，需求尚未发送。请确认后点发送。" })
          return
        }
      } else {
        const d = await api.detail(op.projectId)
        if (q !== seq.current) return
        const found =
          d.runs.some((r) => r.requestId === op.requestId) ||
          d.versions.some((v) => v.requestId === op.requestId)
        if (found) {
          if (op.kind === "generate")
            setDrafts((old) => (old[id]?.trim() === op.prompt ? { ...old, [id]: "" } : old))
          display(d, false)
          void refreshSession()
          announce("已找到原来的操作，没有重复提交。")
          return
        }
      }
      setNotice({ text: "没有查到这次操作。可以按原编号重试，已受理的操作不会重复扣次。", action: "retry" })
    } catch (e) {
      if (errorOf(e).status === 401) {
        expire()
        return
      }
      setNotice({ text: "仍未能确认结果，请联网后再次查询。", action: "check" })
    } finally {
      command.current = false
      setLocked(false)
    }
  }
  function send() {
    const prompt = draft.trim()
    if (
      !prompt ||
      Array.from(prompt).length > 2000 ||
      historical ||
      locked ||
      blocked ||
      !session ||
      pending ||
      activeId
    )
      return
    const requestId = crypto.randomUUID()
    void execute(
      id
        ? { kind: "generate", requestId, baseVersion: current, prompt, projectId: id }
        : { kind: "create", requestId, runId: crypto.randomUUID(), prompt },
    )
  }
  function restore() {
    if (command.current || activeId || !historical || pending) return
    void execute({
      kind: "restore",
      requestId: crypto.randomUUID(),
      projectId: id,
      baseVersion: current,
      targetVersion: selected,
    })
  }
  function download() {
    if (!file || file.projectId !== id || file.number !== selected) return
    const target = URL.createObjectURL(new Blob([file.html], { type: "text/html;charset=utf-8" }))
    const link = document.createElement("a")
    link.href = target
    link.download = `atom-v${selected}.html`
    document.body.appendChild(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(target), 30000)
    close()
    announce("已请求下载，请在浏览器下载列表中查看。")
  }
  function openMenu() {
    setModal("projects")
    if (!session) return
    const q = seq.current
    void api
      .projects()
      .then((p) => {
        if (q === seq.current) setProjects(p.items)
      })
      .catch((e) => {
        if (errorOf(e).status === 401) expire()
      })
  }
  function choose(n: number) {
    close()
    if (n === selected && file) setTab("eye")
    else if (id && n > 0) void view(id, n)
  }
  function action() {
    switch (notice?.action) {
      case "boot":
        void navigate(projectFromURL(), true, true)
        break
      case "refresh":
        void navigate(projectFromURL(), false, true)
        break
      case "check":
        void reconcile()
        break
      case "retry":
        if (pending) void execute(pending)
        break
      case "version":
        void view(id, selected)
        break
    }
  }
  function dismiss() {
    setNotice(undefined)
    setPending(undefined)
  }
  const composer = {
    value: draft,
    update,
    send,
    quota: () => setModal("quota"),
    session,
    locked: locked || !!pending || notice?.action === "boot",
    active: !!activeId,
    historical,
    clarify: detail?.runs.at(-1)?.status === "needs_input",
  }
  return {
    id,
    session,
    projects,
    detail,
    file,
    selected,
    loading,
    tab,
    setTab,
    draft,
    update,
    locked,
    modal,
    setModal,
    notice,
    pending,
    announcement,
    current,
    active,
    historical,
    blocked,
    close,
    go: (target: string) => {
      if (!pending) void navigate(target)
    },
    choose,
    restore,
    download,
    openMenu,
    action,
    dismiss,
    composer,
    reload: () => void view(id, selected),
  }
}
