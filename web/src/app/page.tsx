"use client"

import {
  CheckCircle2,
  ChevronDown,
  Download,
  FileCode2,
  FolderClosed,
  History,
  Plus,
  ShieldCheck,
  X,
} from "lucide-react"
import { Definitions } from "./illustration"
import { Composer, Home, focusInput } from "./home"
import { Confirm, Dialog, Logo, Tabs } from "./shared"
import { Thread } from "./conversation"
import { Pane } from "./preview"
import { dateLabel, isFailure, stageLabel } from "./api"
import { useWorkspace } from "./workspace"

type Studio = ReturnType<typeof useWorkspace>
const actions = {
  boot: "重新连接",
  refresh: "加载最新项目",
  check: "查询原操作",
  retry: "按原编号重试",
  version: "重新加载",
  session: "",
}
function Notices({ app }: { app: Studio }) {
  const { notice, blocked, active, detail, current, historical } = app
  if (notice)
    return (
      <div className="notice" role="alert">
        <p>{notice.text}</p>
        <div className="row">
          {notice.action && actions[notice.action] && (
            <button onClick={app.action} disabled={app.locked}>
              {actions[notice.action]}
            </button>
          )}
          {notice.action === "retry" && <button onClick={app.dismiss}>返回编辑</button>}
          {!notice.action && (
            <button onClick={app.dismiss} aria-label="关闭提示">
              <X className="ico" />
              知道了
            </button>
          )}
        </div>
      </div>
    )
  if (blocked)
    return (
      <p className="warning-text" role="status">
        {blocked}
      </p>
    )
  if (!detail || active) return null
  if (historical)
    return (
      <div className="notice info">
        <p>
          正在回看 v{app.selected}，返回 v{current} 后可继续修改。
        </p>
        <button onClick={() => app.choose(current)}>回到当前版</button>
      </div>
    )
  const r = detail.runs.at(-1)
  if (!r || r.baseVersion !== current) return null
  if (r.status === "needs_input")
    return (
      <div className="notice info" role="status">
        <p>只需补充上面的信息，我会接着原需求做。</p>
      </div>
    )
  if (r.status === "unsupported")
    return (
      <div className="notice" role="status">
        <p>本次未生成新版本。可以换成独立网页内完成的操作。</p>
      </div>
    )
  if (isFailure(r))
    return (
      <div className="notice" role="status">
        <p>{current ? "之前的版本未受影响。" : "没有生成新的版本。"}重新发送会使用 1 次。</p>
        {!app.draft && (
          <button
            onClick={() => {
              app.update(r.prompt)
              focusInput()
            }}
          >
            取回原需求
          </button>
        )}
      </div>
    )
  return null
}

function ModalView({ app: a }: { app: Studio }) {
  const { modal, close, current, selected, file, detail } = a
  if (modal === "quota")
    return (
      <Dialog title="生成次数与隐私" close={close}>
        <p>
          本次可用 {a.session?.quota.remaining ?? "…"} 次。每次受理需求、补充规则或追问都会使用 1
          次，包含未能完成的任务。回看、恢复与下载免费。
        </p>
        <p>
          每日配额按北京时间零点更新，同时受演示站共享额度限制。生成时会将需求和必要的旧版代码发送给
          DeepSeek。
        </p>
        <p>
          项目随当前浏览器保留，匿名身份有效期为 30 天。清除 Cookie
          或换设备后无法找回。请及时下载作品，不要输入真实敏感信息。
        </p>
        <div className="dialog-actions">
          <button className="primary" onClick={close}>
            知道了
          </button>
        </div>
      </Dialog>
    )
  if (modal === "projects")
    return (
      <Dialog title="我的项目" close={close} side>
        <p>仅显示这个浏览器身份下的项目。清除 Cookie 后将无法找回。</p>
        <div className="menu">
          <button onClick={() => a.go("")} disabled={!!a.pending}>
            <Plus className="ico" />
            新建项目
          </button>
          {a.projects.map((p) => (
            <button
              key={p.id}
              className={p.id === a.id ? "selected" : ""}
              onClick={() => {
                if (a.id === p.id) close()
                else a.go(p.id)
              }}
              disabled={!!a.pending}
            >
              <FolderClosed className="ico" />
              <span>
                {p.name}
                <small>
                  {p.currentVersion ? `v${p.currentVersion}` : "暂无版本"} · {dateLabel(p.updatedAt)}
                </small>
              </span>
              {p.id === a.id && <em>当前</em>}
            </button>
          ))}
        </div>
        {!a.projects.length && <p>这里还没有项目。发送第一条需求后，就能从这里继续。</p>}
      </Dialog>
    )
  if (modal === "history" && detail)
    return (
      <Dialog title="版本记录" close={close} side>
        <p>选中后只回看。确认恢复时会创建新版本，旧版本全部保留。</p>
        <div className="menu">
          {detail.versions.map((v) => (
            <button
              key={v.number}
              className={v.number === selected ? "selected" : ""}
              onClick={() => a.choose(v.number)}
            >
              <FileCode2 className="ico" />
              <span>
                <b>
                  v{v.number}　
                  {v.restoredFrom
                    ? `恢复自 v${v.restoredFrom}`
                    : detail.runs.find((r) => r.resultVersion === v.number)?.brief?.title || "网页版本"}
                </b>
                <small>{v.summary}</small>
                <small>{dateLabel(v.createdAt)}</small>
              </span>
              {v.number === current ? <em>当前</em> : v.number === selected ? <em>回看中</em> : null}
            </button>
          ))}
        </div>
      </Dialog>
    )
  if (modal === "restore" && file)
    return (
      <Confirm title={`恢复 v${selected}？`} close={close} yes="确认恢复" accept={a.restore}>
        <p>
          将 v{selected} 的代码另存为 v{current + 1}，并作为当前版本。原 v{current}{" "}
          仍可回看。恢复不消耗次数，新版不会带入原版的本机记录。
        </p>
      </Confirm>
    )
  if (modal === "download" && file)
    return (
      <Confirm title={`下载 v${selected} 网页？`} close={close} yes="下载 HTML" accept={a.download}>
        <p>下载单个 HTML 文件，可离线打开。文件不包含对话、工作台身份和预览里输入的数据。</p>
        <p>下载后将脱离工作台隔离预览。请先核对页面内容，只打开你信任的文件。</p>
      </Confirm>
    )
  return null
}
export default function Page() {
  const a = useWorkspace()
  const { detail, active, current, selected, file, tab, setTab, locked, pending } = a
  const latest = detail?.runs.at(-1)
  const writing = !!pending || locked
  const main = () => a.go("")
  return (
    <main id="root">
      <Definitions />
      {detail && a.session ? (
        <section id="studio">
          <header className="top">
            <div className="studioName">
              <Logo home={main} />
              <i className="divider" aria-hidden="true" />
              <button
                className="project-title"
                onClick={a.openMenu}
                aria-label={"切换项目，" + detail.project.name}
              >
                <span className="clipped">{detail.project.name}</span>
                <ChevronDown className="ico" />
              </button>
              <button aria-label="新建项目" title="新建项目" onClick={main} disabled={writing}>
                <Plus className="ico" />
                <span className="wide">新建</span>
              </button>
            </div>
            <div className="row tools">
              <button
                className="outline"
                onClick={() => a.setModal("history")}
                aria-label="版本记录"
                title="版本记录"
                disabled={!current || !!active || writing}
              >
                <History className="ico" />
                <span className="wide">版本记录</span>
              </button>
              <button
                className="outline"
                onClick={() => a.setModal("download")}
                aria-label="下载网页"
                title="下载网页"
                disabled={!file}
              >
                <Download className="ico" />
                <span className="wide">下载网页</span>
              </button>
            </div>
          </header>
          <div className="mobile-nav">
            <Tabs tab={tab} setTab={setTab} hasCode={!!file} mobile />
          </div>
          <div className="workspace" data-tab={tab}>
            <section className="chat" aria-label="项目对话">
              <h2>
                项目对话
                <span className="saver" role="status">
                  {active ? (
                    <>
                      <i className="spinner" />
                      {stageLabel[active.status]}
                    </>
                  ) : current ? (
                    <>
                      <CheckCircle2 className="ico" />v{current} 已保存
                    </>
                  ) : (
                    <>
                      <ShieldCheck className="ico" />
                      仅自己可见
                    </>
                  )}
                </span>
              </h2>
              <Thread key={a.id} detail={detail} view={a.choose} visible={tab === "chat"} />
              <div className="chat-bottom">
                <Notices app={a} />
                {current > 0 &&
                  !active &&
                  !a.notice &&
                  !a.draft &&
                  !a.historical &&
                  !a.blocked &&
                  latest?.status === "saved" &&
                  current === latest.resultVersion && (
                    <button
                      className="suggestEdit"
                      onClick={() => {
                        a.update("保留现有功能，把页面主色改为深绿色。")
                        focusInput()
                      }}
                    >
                      试试修改配色
                    </button>
                  )}
                <Composer {...a.composer} />
              </div>
            </section>
            <Pane
              key={a.id + ":" + selected}
              tab={tab}
              setTab={setTab}
              hasCode={!!file}
              selected={selected}
              current={current}
              active={active}
              file={file}
              expiresAt={a.session.expiresAt}
              loading={a.loading}
              locked={writing}
              back={() => a.choose(current)}
              restore={() => a.setModal("restore")}
              previous={() => a.choose(selected - 1)}
              reload={a.reload}
            />
          </div>
        </section>
      ) : (
        <Home
          composer={a.composer}
          projects={a.projects}
          open={a.go}
          menu={a.openMenu}
          notice={<Notices app={a} />}
        />
      )}
      <ModalView app={a} />
      <div className="visually-hidden" aria-live="polite">
        {a.announcement}
      </div>
    </main>
  )
}
