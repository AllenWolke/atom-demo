import { useLayoutEffect, useRef } from "react"
import type { ReactNode } from "react"
import { ChevronDown, ChevronRight, CodeXml, FileCode2, ListChecks } from "lucide-react"
import { type Detail, type Run, type Summary, failure, isFailure, stageLabel } from "./api"

function Agent({
  dev = false,
  pending = false,
  children,
}: {
  dev?: boolean
  pending?: boolean
  children: ReactNode
}) {
  return (
    <div className="agent">
      <span className={"identity" + (dev ? " dev" : "")}>
        {dev ? <CodeXml className="ico" /> : <ListChecks className="ico" />}
      </span>
      <div className="agent-content">
        <div className="title">
          {dev ? "开发助手" : "规划助手"}
          {pending && <span aria-hidden="true" className="spinner" />}
        </div>
        {children}
      </div>
    </div>
  )
}
type CardProps = { version: Summary; current: number; view: (number: number) => void; title?: string }
function Card({ version: v, current, view, title }: CardProps) {
  return (
    <button className="version-card" onClick={() => view(v.number)}>
      <FileCode2 className="ico" />
      <span>
        v{v.number}　{title || v.summary}
        <small>{v.number === current ? "当前版本" : "查看此版本"}</small>
      </span>
      <ChevronRight className="ico" />
    </button>
  )
}
function Turn({
  run: r,
  version,
  current,
  view,
}: {
  run: Run
  version?: Summary
  current: number
  view: (n: number) => void
}) {
  const pending = !r.finishedAt
  const brief = r.brief
  const planned = brief?.action === "build"
  const dev = r.modelCalls >= 2
  const saved = r.status === "saved"
  return (
    <>
      <div className="usertext">{r.prompt}</div>
      <Agent pending={pending && !dev}>
        {brief && <p>{brief.message}</p>}
        {!brief && pending && <p role="status">{stageLabel[r.status]}…</p>}
        {brief && planned && (
          <details key={pending ? "now" : "past"} open={pending}>
            <summary>
              查看计划与执行步骤
              <ChevronDown className="ico" />
            </summary>
            <ol>
              {brief.preserve.map((s, i) => (
                <li key={"p" + i}>保留{s}</li>
              ))}
              {brief.steps.map((s, i) => (
                <li key={i}>{s}</li>
              ))}
              {dev && <li>已交给开发助手{r.baseVersion > 0 ? `，沿用 v${r.baseVersion}` : ""}</li>}
              {saved && <li>已检查页面结构和离线依赖，保存为 v{r.resultVersion}</li>}
            </ol>
          </details>
        )}
        {!dev && isFailure(r) && <p className="danger">{failure(r)}</p>}
        {!dev && !pending && (
          <small>
            {stageLabel[r.status]} · 模型调用 {r.modelCalls} 次
          </small>
        )}
      </Agent>
      {dev && (
        <Agent dev pending={pending}>
          {pending && <p role="status">{stageLabel[r.status]}…</p>}
          {saved && version && (
            <>
              <p>{version.summary}</p>
              <p className="verify">
                <b>试一试</b>　{brief?.steps.at(-1) || "在预览里改一项输入，检查结果是否符合预期。"}
              </p>
              <Card version={version} current={current} view={view} title={brief?.title} />
            </>
          )}
          {isFailure(r) && <p className="danger">{failure(r)}</p>}
          <small className="call-detail">
            {pending ? "任务进行中" : stageLabel[r.status]} · 模型调用 {r.modelCalls} 次
          </small>
        </Agent>
      )}
    </>
  )
}

export function Thread({
  detail,
  view,
  visible,
}: {
  detail: Detail
  view: (n: number) => void
  visible: boolean
}) {
  const el = useRef<HTMLDivElement>(null)
  const current = detail.project.currentVersion
  const latest = detail.runs.at(-1)
  const keepAtEnd = useRef(true)
  useLayoutEffect(() => {
    const node = el.current
    if (node && keepAtEnd.current) node.scrollTo({ top: node.scrollHeight, behavior: "instant" })
  }, [latest?.id, latest?.status, current, visible])
  const items: Array<Run | Summary> = [
    ...detail.runs,
    ...detail.versions.filter((v) => !!v.restoredFrom),
  ].sort((a, b) => a.createdAt.localeCompare(b.createdAt))
  return (
    <div
      className="thread"
      ref={el}
      role="region"
      tabIndex={0}
      aria-label="对话记录"
      onScroll={(e) => {
        const n = e.currentTarget
        keepAtEnd.current = n.scrollHeight - n.scrollTop - n.clientHeight < 100
      }}
    >
      {!items.length && <p className="empty-thread">描述想要的功能，从第一版开始。</p>}
      {items.map((x) =>
        "prompt" in x ? (
          <Turn
            key={x.id}
            run={x}
            version={detail.versions.find((v) => v.number === x.resultVersion)}
            current={current}
            view={view}
          />
        ) : (
          <Agent key={x.requestId} dev>
            <p>
              已恢复 v{x.restoredFrom}，另存为 v{x.number}。其他版本仍然保留。
            </p>
            <Card version={x} current={current} view={view} />
          </Agent>
        ),
      )}
    </div>
  )
}
