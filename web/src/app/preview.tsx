import { useCallback, useLayoutEffect, useRef, useState } from "react"
import { HardDrive, RotateCcw, Eye, ShieldCheck } from "lucide-react"
import { type Version, type Run, stageLabel } from "./api"
import { Confirm, Tabs, type TabsProps } from "./shared"
import { Mark } from "./illustration"

const limit = 32 * 1024
const byteLen = (text: string) => new TextEncoder().encode(text).length
const storageWarning = "浏览器无法保存。操作仍可继续，请在离开前记录重要内容。"
function initial(key: string) {
  try {
    const stored = localStorage.getItem(key)
    if (stored !== null) {
      if (byteLen(stored) > limit) throw Error()
      JSON.parse(stored)
      return { json: stored, enabled: true, warning: "" }
    }
  } catch {
    return {
      json: "null",
      enabled: false,
      warning: "无法读取本机数据，请检查浏览器存储权限或清除此版记录。",
    }
  }
  return { json: "null", enabled: false, warning: "" }
}

// This bridge is added only to the sandboxed preview, never to the exported source.
// The child cannot select the storage key. Parent data is encoded as inert text.
export function frameDoc(file: Version, channel: string, json: string, origin: string) {
  const csp =
    "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; media-src 'none'; worker-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
  const bridge = `<meta http-equiv="Content-Security-Policy" content="${csp}"><meta name="referrer" content="no-referrer"><script>
 (function(){
   "use strict";
   const send=(kind,value)=>parent.postMessage({channel:${JSON.stringify(channel)},version:${file.number},kind,value},${JSON.stringify(origin)});
   let snapshot=decodeURIComponent(${JSON.stringify(encodeURIComponent(json))});
   Object.defineProperty(window,'atomState',{value:Object.freeze({
     read:function(){return JSON.parse(snapshot)},
     write:function(value){
       try {
         const next=JSON.stringify(value);
         if(typeof next!=='string'||new TextEncoder().encode(next).length>32768){send('size');return false}
         snapshot=next;send('state',next);return true
       } catch {send('size');return false}
     }
   })});
   addEventListener('error',()=>send('fault'));
   addEventListener('unhandledrejection',()=>send('fault'));
   addEventListener('DOMContentLoaded',()=>send('mounted'),{once:true});
   document.currentScript.remove();
 })();
 </script>`
  // Insert before any authored markup can execute, including malformed heads.
  return file.html.replace(
    /^<!doctype\s+html[^>]*>\s*(?:<html\b[^>]*>\s*)?(?:<head\b[^>]*>)?/i,
    (start) => start + bridge,
  )
}
type Props = TabsProps & {
  file?: Version
  expiresAt: string
  active?: Run
  selected: number
  current: number
  loading: boolean
  back: () => void
  restore: () => void
  previous: () => void
  reload: () => void
  locked: boolean
}
export function Pane(props: Props) {
  const { file, current, active, tab, setTab, selected, loading } = props
  const [epoch, setEpoch] = useState(0)
  const [state, setState] = useState<"loading" | "loaded" | "error">("loading")
  const historical = selected > 0 && selected !== current
  const code = tab === "code"
  const error = state === "error" && !code
  const wait = loading || !file || (!code && state !== "loaded")
  const status = loading
    ? "正在加载"
    : file
      ? code
        ? "只读源码"
        : error
          ? "预览异常"
          : state === "loading"
            ? "正在加载"
            : historical
              ? "历史预览"
              : active
                ? "保留当前预览"
                : "预览已加载"
      : current
        ? "尚未加载"
        : "等待首版"
  const key = file
    ? ["atom:v1", props.expiresAt, file.projectId, file.number, file.contentHash].join(":")
    : ""
  return (
    <section className="pane" aria-label="作品区">
      <div className="pane-tools">
        <Tabs hasCode={!!file} tab={tab} setTab={setTab} />
        <span
          className={`view-status ${error ? "error" : historical ? "warn" : wait ? "wait" : ""}`}
          role="status"
        >
          {selected > 0 ? `v${selected} · ` : ""}
          {status}
        </span>
      </div>
      {historical && (
        <div className="oldbar">
          <b>
            正在回看 v{selected}，当前为 v{current}
          </b>
          <button className="outline" onClick={props.back}>
            返回当前版
          </button>
          <button className="primary" disabled={props.locked || !!active || !file} onClick={props.restore}>
            <RotateCcw className="ico" />
            恢复此版
          </button>
        </div>
      )}
      {file ? (
        <Frame
          key={key + ":" + epoch}
          file={file}
          storageKey={key}
          code={code}
          change={setState}
          reset={() => {
            setState("loading")
            setEpoch((e) => e + 1)
          }}
          error={error}
          previous={props.previous}
          chat={() => setTab("chat")}
        />
      ) : (
        <div className="view">
          <section className="waiting">
            <Mark />
            <h3>
              {loading
                ? "正在加载作品"
                : active
                  ? stageLabel[active.status]
                  : current
                    ? "无法加载这个版本"
                    : "还没有可预览的版本"}
            </h3>
            <p>
              {loading
                ? "请稍候。"
                : active
                  ? "完成后会自动打开预览，无须刷新。"
                  : current
                    ? "请检查网络，再试一次。"
                    : "在对话里补充需求后，可以继续生成。"}
            </p>
            {!loading && current > 0 ? (
              <button className="outline" onClick={props.reload}>
                重新加载
              </button>
            ) : (
              <button className="outline mobile-only" onClick={() => setTab("chat")}>
                回到对话
              </button>
            )}
          </section>
        </div>
      )}
    </section>
  )
}
type FrameProps = {
  file: Version
  storageKey: string
  code: boolean
  error: boolean
  reset: () => void
  change: (value: "loaded" | "error") => void
  previous: () => void
  chat: () => void
}
function Frame({ file, storageKey, code, error, reset, change, previous, chat }: FrameProps) {
  const iframe = useRef<HTMLIFrameElement>(null)
  const supports = /\batomState\b/.test(file.html)
  const [boot] = useState(() => {
    const data = supports ? initial(storageKey) : { enabled: false, json: "null", warning: "" }
    const channel = crypto.randomUUID()
    return { ...data, channel, source: frameDoc(file, channel, data.json, location.origin) }
  })
  const snapshot = useRef(boot.json)
  const [enabled, setEnabled] = useState(boot.enabled)
  const allowed = useRef(boot.enabled)
  const [warning, setWarning] = useState(boot.warning)
  const [clear, setClear] = useState(false)
  const [saved, setSaved] = useState(boot.enabled && boot.json !== "null")
  const frameState = useRef({ loaded: false, mounted: false, failed: false, retired: false })
  const write = useCallback(
    (json: string) => {
      try {
        localStorage.setItem(storageKey, json)
        setWarning("")
        setSaved(json !== "null")
        allowed.current = true
        setEnabled(true)
      } catch {
        allowed.current = false
        setEnabled(false)
        setSaved(false)
        setWarning(storageWarning)
      }
    },
    [storageKey],
  )
  function clearData() {
    try {
      localStorage.removeItem(storageKey)
      allowed.current = false
      frameState.current.retired = true
      reset()
    } catch {
      setWarning("未能清除，请检查浏览器存储设置。")
      setClear(false)
    }
  }
  useLayoutEffect(() => {
    const f = frameState.current
    function fault() {
      f.failed = true
      change("error")
    }
    const timer = setTimeout(() => {
      if (!f.mounted || !f.loaded) fault()
    }, 12000)
    function receive(event: MessageEvent) {
      if (f.retired || event.source !== iframe.current?.contentWindow || event.origin !== "null") return
      const d = event.data
      if (!d || typeof d !== "object" || d.channel !== boot.channel || d.version !== file.number) return
      if (d.kind === "fault") fault()
      if (d.kind === "mounted") {
        f.mounted = true
        if (f.loaded && !f.failed) change("loaded")
      }
      if (!supports || f.failed) return
      if (d.kind === "size") {
        setSaved(false)
        setWarning("单版最多保存 32 KiB。请减少记录，最近更改未保存。")
        return
      }
      if (
        d.kind !== "state" ||
        typeof d.value !== "string" ||
        d.value.length > limit ||
        byteLen(d.value) > limit
      )
        return
      try {
        JSON.parse(d.value)
      } catch {
        return
      }
      snapshot.current = d.value
      if (allowed.current) write(d.value)
    }
    const otherTab = (ev: StorageEvent) => {
      if (ev.key === storageKey && ev.newValue === null) {
        allowed.current = false
        setEnabled(false)
        setSaved(false)
        setWarning("此版记录已在其他窗口清除，本页已停止保存。")
      }
    }
    window.addEventListener("message", receive)
    window.addEventListener("storage", otherTab)
    return () => {
      window.removeEventListener("message", receive)
      window.removeEventListener("storage", otherTab)
      clearTimeout(timer)
    }
  }, [boot.channel, file.number, storageKey, change, supports, write])
  function loaded() {
    const f = frameState.current
    if (f.retired) return
    if (f.loaded) {
      f.failed = true
      change("error")
      return
    }
    f.loaded = true
    if (f.mounted && !f.failed) change("loaded")
  }
  return (
    <>
      <div className="view">
        <iframe
          ref={iframe}
          id="artwork"
          sandbox="allow-scripts"
          title="生成网页预览"
          srcDoc={boot.source}
          referrerPolicy="no-referrer"
          hidden={code || error}
          onLoad={loaded}
        />
        <pre id="source" role="region" tabIndex={0} aria-label="当前版本的只读源码" hidden={!code}>
          {file.html}
        </pre>
        {error && (
          <section className="waiting" role="alert">
            <Mark />
            <h3>这版网页运行遇到问题</h3>
            <p>代码已保存。你可以回到对话说明问题，或查看其他版本。</p>
            <div className="row">
              <button className="outline" onClick={chat}>
                回到对话
              </button>
              {file.number > 1 && (
                <button className="outline" onClick={previous}>
                  <Eye className="ico" />
                  回看上一版
                </button>
              )}
            </div>
          </section>
        )}
      </div>
      {!code && !error && (
        <div className="storagebar">
          {supports ? (
            <>
              <button
                role="switch"
                aria-checked={enabled}
                onClick={() => (enabled ? setClear(true) : write(snapshot.current))}
                aria-label="记在本机"
              >
                <i aria-hidden="true" />
                记在本机
              </button>
              <span role="status" className={warning ? "danger" : ""}>
                {warning ||
                  (enabled
                    ? saved
                      ? "已保存到此浏览器，仅限本版"
                      : "已开启，仅保存本版的操作"
                    : "仅本次预览，刷新后清空")}
              </span>
              {(enabled || warning) && <button onClick={() => setClear(true)}>清除</button>}
            </>
          ) : (
            <span>
              <ShieldCheck className="ico" />
              预览输入仅本次有效，切换版本或刷新后清空。
            </span>
          )}
        </div>
      )}
      {clear && (
        <Confirm
          title="清除这版作品的本机记录？"
          close={() => setClear(false)}
          yes="清除并关闭保存"
          accept={clearData}
        >
          <p>
            <HardDrive className="ico" /> 将清除这台设备上 v{file.number}{" "}
            的作品数据并重置预览。项目、对话、代码和其他版本不受影响。
          </p>
        </Confirm>
      )}
    </>
  )
}
