import { useLayoutEffect, useRef } from "react"
import type { ReactNode } from "react"
import { X, Eye, MessageCircle, CodeXml } from "lucide-react"
import { Mark } from "./illustration"

export function Logo({ home }: { home: () => void }) {
  return (
    <button className="logo" onClick={home} aria-label="Atom Studio，返回创建页">
      <Mark />
      <span className="brandWord">Atom Studio</span>
    </button>
  )
}

export function Dialog({
  title,
  children,
  close,
  side = false,
}: {
  title: string
  children: ReactNode
  close: () => void
  side?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const el = ref.current!
    const trigger = document.activeElement as HTMLElement | null
    el.showModal()
    el.querySelector<HTMLButtonElement>("[data-cancel]")?.focus()
    return () => {
      el.close()
      if (trigger?.isConnected) trigger.focus({ preventScroll: true })
      else document.querySelector<HTMLElement>("[aria-label='版本记录']")?.focus()
    }
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby="popup-title"
      className={side ? "side" : ""}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          const box = e.currentTarget.getBoundingClientRect()
          if (
            e.clientX < box.left ||
            e.clientX > box.right ||
            e.clientY < box.top ||
            e.clientY > box.bottom
          )
            close()
        }
      }}
    >
      <div className="dialog-head">
        <h2 id="popup-title">{title}</h2>
        <button aria-label="关闭" className="iconOnly" onClick={close}>
          <X className="ico" />
        </button>
      </div>
      {children}
    </dialog>
  )
}
export function Confirm({
  title,
  yes,
  close,
  accept,
  children,
}: {
  title: string
  yes: string
  close: () => void
  accept: () => void
  children: ReactNode
}) {
  return (
    <Dialog title={title} close={close}>
      {children}
      <div className="dialog-actions">
        <button data-cancel className="outline" onClick={close}>
          取消
        </button>
        <button className="primary" onClick={accept}>
          {yes}
        </button>
      </div>
    </Dialog>
  )
}

export type Tab = "chat" | "eye" | "code"
export type TabsProps = { tab: Tab; setTab: (v: Tab) => void; hasCode: boolean; mobile?: boolean }
const tabs = [
  ["chat", "对话", MessageCircle],
  ["eye", "预览", Eye],
  ["code", "代码", CodeXml],
] as const
export function Tabs({ tab, setTab, hasCode, mobile }: TabsProps) {
  return (
    <div className="segment" role="group" aria-label="切换工作台视图">
      {tabs.slice(mobile ? 0 : 1).map(([id, title, Icon]) => (
        <button
          key={id}
          aria-pressed={tab === id || (!mobile && tab === "chat" && id === "eye")}
          onClick={() => setTab(id)}
          disabled={id === "code" && !hasCode}
        >
          <Icon className="ico" />
          {title}
        </button>
      ))}
    </div>
  )
}
