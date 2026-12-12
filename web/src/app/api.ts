export type Session = {
  newVisitor: boolean
  expiresAt: string
  generationEnabled: boolean
  quota: { remaining: number; resetsAt: string; lifetimeExhausted: boolean }
}
export type Project = {
  id: string
  name: string
  createRequestId: string
  currentVersion: number
  createdAt: string
  updatedAt: string
}
export type Brief = {
  action: "build" | "clarify" | "unsupported"
  title: string
  message: string
  steps: string[]
  preserve: string[]
}
export type Stage =
  | "accepted"
  | "planning"
  | "generating"
  | "checking"
  | "saved"
  | "needs_input"
  | "unsupported"
  | "failed"
  | "interrupted"
export type Run = {
  id: string
  projectId: string
  requestId: string
  baseVersion: number
  prompt: string
  status: Stage
  brief: Brief | null
  errorCode: string | null
  resultVersion: number | null
  model: string
  modelCalls: number
  inputTokens: number | null
  outputTokens: number | null
  createdAt: string
  updatedAt: string
  finishedAt: string | null
}
export type Summary = {
  projectId: string
  number: number
  requestId: string
  parentNumber: number | null
  restoredFrom: number | null
  summary: string
  contentHash: string
  createdAt: string
}
export type Version = Summary & { html: string }
export type Detail = { project: Project; runs: Run[]; versions: Summary[]; activeRunId: string | null }
export type Operation =
  | { kind: "create"; requestId: string; prompt: string; runId: string }
  | { kind: "generate"; requestId: string; prompt: string; baseVersion: number; projectId: string }
  | { kind: "restore"; requestId: string; targetVersion: number; baseVersion: number; projectId: string }

export class ServiceError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public id?: string,
  ) {
    super(message)
  }
}
async function request<T>(path: string, body?: object): Promise<T> {
  const ctl = new AbortController()
  const timer = window.setTimeout(() => ctl.abort(), 30000)
  try {
    const response = await fetch("/api" + path, {
      signal: ctl.signal,
      cache: "no-store",
      credentials: "same-origin",
      method: body ? "POST" : "GET",
      ...(body && { body: JSON.stringify(body), headers: { "Content-Type": "application/json" } }),
    })
    const data = await response.json()
    if (!response.ok) throw new ServiceError(response.status, data.code, data.message, data.requestId)
    return data as T
  } catch (e) {
    if (e instanceof ServiceError) throw e
    throw new ServiceError(0, "NETWORK", "暂时连不上工作台，请检查网络。")
  } finally {
    clearTimeout(timer)
  }
}

export const api = {
  session: () => request<Session>("/session", {}),
  projects: () => request<{ items: Project[] }>("/projects"),
  create: (requestId: string, prompt: string) =>
    request<Project>("/projects", { requestId, name: Array.from(prompt).slice(0, 60).join("").trim() }),
  detail: (id: string) => request<Detail>("/projects/" + id),
  submit: (id: string, requestId: string, baseVersion: number, prompt: string) =>
    request<Run>(`/projects/${id}/runs`, { requestId, baseVersion, prompt }),
  run: (id: string, runId: string) => request<Run>(`/projects/${id}/runs/${runId}`),
  version: (id: string, n: number) => request<Version>(`/projects/${id}/versions/${n}`),
  restore: (id: string, requestId: string, baseVersion: number, targetVersion: number) =>
    request<Summary>(`/projects/${id}/restore`, { requestId, baseVersion, targetVersion }),
}

export const stageLabel: Record<Stage, string> = {
  accepted: "已收到需求",
  planning: "正在规划应用",
  generating: "正在编写网页",
  checking: "正在检查网页结构",
  saved: "已保存",
  needs_input: "请补充一项信息",
  unsupported: "超出当前能力",
  failed: "生成未完成",
  interrupted: "任务已中断",
}
const failures: Record<string, string> = {
  MODEL_AUTH: "模型服务暂时无法认证，请联系站点维护者。",
  MODEL_BALANCE: "模型服务额度不足，请联系站点维护者。",
  MODEL_RATE_LIMIT: "模型服务繁忙，请稍后再试。",
  MODEL_TIMEOUT: "模型响应超时，请稍后再试。",
  MODEL_UNAVAILABLE: "模型服务暂时不可用，请稍后再试。",
  MODEL_EMPTY: "没有收到生成内容，试着简化需求后重新发送。",
  MODEL_TRUNCATED: "输出太长，试着先做最重要的一项功能。",
  MODEL_INVALID: "生成结果格式有误，请调整需求后重新发送。",
  INVALID_ARTIFACT: "网页未通过结构或离线依赖检查，请简化需求再试。",
  SAVE_FAILED: "保存失败，原来的版本还在。请稍后再试。",
  STALE_BASE: "项目已更新，请在最新版本上继续。",
  RUN_EXPIRED: "生成超时或服务已重启。任务已结束，可以重新发送。",
}
export function failure(run: Run) {
  return failures[run.errorCode || ""] || "任务未能完成，稍后可以重新发送。"
}
export function disabledReason(s: Session | null) {
  if (!s) return ""
  if (!s.generationEnabled) return "暂时无法生成，已有作品仍可查看、恢复与下载。"
  if (s.quota.lifetimeExhausted) return "演示生成额度已用完，已有作品仍可使用。"
  if (!s.quota.remaining) return "今日次数已用完，北京时间次日零点更新。"
  return ""
}
export function isFailure(r?: Run) {
  return r?.status === "failed" || r?.status === "interrupted"
}
export function dateLabel(value: string) {
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(value))
}
