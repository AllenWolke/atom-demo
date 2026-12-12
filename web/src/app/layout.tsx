import type { Metadata, Viewport } from "next"
import type { ReactNode } from "react"
import "./base.css"
import "./studio.css"

export const metadata: Metadata = {
  title: "Atom Studio · 用对话做应用",
  description: "用自己的话描述需求，生成能直接试用、继续修改和离线下载的网页。",
  icons: { icon: "/mark.svg" },
}
export const viewport: Viewport = { width: "device-width", initialScale: 1, themeColor: "#f7f8fc" }

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <html lang="zh-CN">
      <body>{children}</body>
    </html>
  )
}
