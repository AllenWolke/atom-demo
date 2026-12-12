import { test, expect, type Page } from "@playwright/test"
import { readFile } from "node:fs/promises"
import { pathToFileURL } from "node:url"

const button = (page: Page, text: string) => page.getByRole("button", { name: text, exact: true })
const frame = (p: Page) => p.frameLocator("#artwork")
const input = (p: Page) => p.locator("#ask")
const remaining = (p: Page) => p.locator(".quota strong")
async function open(p: Page) {
  await p.goto("/")
  await expect(remaining(p)).toHaveText("16")
}
async function submit(p: Page, text: string) {
  await input(p).fill(text)
  // The session may be ready while the initial project list is still loading.
  await expect(p.locator(".composer-foot .primary")).toBeEnabled()
  await input(p).press("Enter")
}
async function ready(p: Page, n = 1) {
  await expect(p.locator(".view-status")).toHaveText(`v${n} · 预览已加载`)
  await expect(frame(p).locator("h1")).toBeVisible()
}
async function confirmRestore(p: Page) {
  const dialog = p.getByRole("dialog", { name: "恢复 v1？" })
  const confirm = dialog.getByRole("button", { name: "确认恢复" })
  await expect(confirm).toBeInViewport()
  const [response] = await Promise.all([
    p.waitForResponse("**/api/projects/*/restore", { timeout: 9000 }),
    confirm.click(),
  ])
  expect(response.status()).toBe(201)
  expect(await response.json()).toMatchObject({ number: 3, parentNumber: 2, restoredFrom: 1 })
  await expect(dialog).toBeHidden()
  await ready(p, 3)
}
async function add(p: Page, text: string) {
  const f = frame(p)
  await f.getByLabel("名称").fill(text)
  await f.getByRole("button", { name: "添加" }).click()
  await expect(f.locator("li").last()).toHaveText(text)
}
async function noOverflow(p: Page) {
  const widths = await p.evaluate(() => [
    document.body.scrollWidth,
    document.documentElement.scrollWidth,
    innerWidth,
  ])
  expect(Math.max(widths[0], widths[1])).toBeLessThanOrEqual(widths[2])
}

test("early draft survives hydration and a slow session without a submission", async ({
  page: p,
}) => {
  // Keep static HTML visible while the browser is still downloading the React chunks.
  function gate() {
    let open!: () => void
    const wait = new Promise<void>((resolve) => {
      open = resolve
    })
    return { open, wait }
  }
  const scripts = gate()
  const session = gate()
  const projects = gate()
  let writes = 0
  p.on("request", (req) => {
    if (req.method() === "POST" && req.url().includes("/api/projects")) writes++
  })
  await p.route("**/_next/static/**/*.js*", async (route) => {
    await scripts.wait
    await route.continue()
  })
  await p.route("**/api/session", async (route) => {
    await session.wait
    await route.continue()
  })
  await p.route("**/api/projects", async (route) => {
    if (route.request().method() === "GET") await projects.wait
    await route.continue()
  })
  const draft = "快速粘贴的需求\n保留空格和换行  "
  const menu = button(p, "我的项目")
  const sample = p.locator(".sample").first()
  try {
    await p.goto("/", { waitUntil: "commit" })
    await input(p).fill(draft)
    await expect(input(p)).toHaveValue(draft)
    await expect.soft(menu).toBeDisabled({ timeout: 1200 })
    await expect.soft(sample).toBeDisabled({ timeout: 1200 })
    scripts.open()
    await expect(sample).toBeEnabled()
    await expect(input(p)).toHaveValue(draft)
    await expect(menu).toBeDisabled()
    await sample.click()
    await button(p, "取消").click()
    await expect(input(p)).toHaveValue(draft)
    session.open()
    await expect(remaining(p)).toHaveText("16")
    await expect(button(p, "生成应用")).toBeDisabled()
    await expect(menu).toBeDisabled()
    await input(p).press("Enter")
    await expect(input(p)).toHaveValue(draft)
    expect(writes).toBe(0)
  } finally {
    scripts.open()
    session.open()
    projects.open()
  }
  await expect(button(p, "生成应用")).toBeEnabled()
  await expect(input(p)).toHaveValue(draft)
  await menu.click()
  await expect(p.getByRole("dialog")).toContainText("这里还没有项目")
  await p.keyboard.press("Escape")
  await input(p).clear()
  await sample.click()
  await expect(input(p)).toHaveValue(/清单/)
  expect(writes).toBe(0)
})

test("draft, examples, IME, quota, navigation and keyboard", async ({ page: p }) => {
  await open(p)
  const ask = input(p)
  let charges = 0
  p.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/runs")) charges++
  })
  await ask.press("Enter")
  await expect(p.locator("#inputError")).toBeVisible()
  await ask.fill("花".repeat(2001))
  await ask.press("Enter")
  await expect(p.locator("#inputError")).toContainText("2,000")
  await ask.fill("自己写的需求")
  await button(p, "业务").click()
  await p.getByRole("button", { name: /票据核对/ }).click()
  await expect(button(p, "取消")).toBeFocused()
  await p.keyboard.press("Escape")
  await expect(ask).toHaveValue("自己写的需求")
  await expect(p.getByRole("button", { name: /票据核对/ })).toBeFocused()
  await p.getByRole("button", { name: /预算进度/ }).click()
  await button(p, "替换草稿").click()
  await expect(ask).toHaveValue(/预算/)
  await ask.press("Shift+Enter")
  await ask.dispatchEvent("compositionstart")
  await ask.dispatchEvent("keydown", { key: "Enter", keyCode: 229, isComposing: true })
  await ask.dispatchEvent("compositionend")
  await p.locator(".quota").click()
  await expect(p.getByRole("dialog")).toContainText("每日配额")
  await p.keyboard.press("Escape")
  expect(charges).toBe(0)
  await expect(remaining(p)).toHaveText("16")
  await submit(p, "第一个作品")
  await ready(p)
  await input(p).fill("第一份草稿")
  await button(p, "新建项目").click()
  await expect(input(p)).toHaveValue("")
  await input(p).fill("首页草稿")
  await button(p, "我的项目").click()
  await p.locator(".menu button").filter({ hasText: "第一个作品" }).click()
  await expect(input(p)).toHaveValue("第一份草稿")
  await button(p, "新建项目").click()
  await expect(input(p)).toHaveValue("首页草稿")
  await submit(p, "另一个作品")
  await ready(p)
  await p.locator(".project-title").click()
  await p.locator(".menu button").filter({ hasText: "第一个作品" }).click()
  await expect(input(p)).toHaveValue("第一份草稿")
  expect(charges).toBe(2)
})

test("real stages, drafts, same frame, save, history, restore and offline download", async ({
  page: p,
  browser,
}) => {
  await open(p)
  let posts = 0
  const network: string[] = []
  p.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/runs")) posts++
    if (req.postData()) network.push(req.postData()!)
  })
  await submit(p, "分阶段做记录")
  await expect(p.locator(".saver")).toContainText("正在规划")
  await input(p).fill("下一步不要丢")
  await expect(p.locator(".saver")).toContainText("正在编写")
  await expect(p.locator(".agent-content details")).toHaveAttribute("open", "")
  await expect(p.locator(".thread")).toContainText("已交给开发助手")
  await ready(p)
  await expect(input(p)).toHaveValue("下一步不要丢")
  await expect(p.locator(".call-detail")).toContainText("2 次")
  const save = p.getByRole("switch", { name: "记在本机" })
  await expect(save).toHaveAttribute("aria-checked", "false")
  await add(p, "不保留的记录")
  await p.reload()
  await ready(p)
  await expect(frame(p).locator("li")).toHaveCount(0)
  await save.click()
  const local = "本机限定的短句"
  await add(p, local)
  await add(p, "</script><p>纯文本</p>")
  await expect(p.locator(".storagebar")).toContainText("已保存到此浏览器")
  await frame(p).locator("#value").fill("未提交")
  await button(p, "代码").click()
  const source = await p.locator("#source").textContent()
  expect(source).not.toContain(local)
  expect(source).not.toContain("postMessage")
  expect(source).not.toContain("__Host-")
  await button(p, "预览").click()
  await expect(frame(p).locator("#value")).toHaveValue("未提交")
  await p.reload()
  await ready(p)
  await expect(frame(p).locator("li")).toHaveText([local, "</script><p>纯文本</p>"])
  await submit(p, "标题改一下")
  await ready(p, 2)
  await expect(frame(p).locator("li")).toHaveCount(0)
  await expect(save).toHaveAttribute("aria-checked", "false")
  await button(p, "版本记录").click()
  await p.locator(".menu button").filter({ hasText: "v1" }).click()
  await expect(p.locator(".view-status")).toHaveText("v1 · 历史预览")
  await expect(frame(p).locator("li")).toHaveCount(2)
  await expect(button(p, "发送")).toBeDisabled()
  await button(p, "恢复此版").click()
  await expect(button(p, "取消")).toBeFocused()
  await p.keyboard.press("Escape")
  await expect(button(p, "恢复此版")).toBeFocused()
  await expect(p.locator(".saver")).toContainText("v2")
  await button(p, "恢复此版").click()
  await confirmRestore(p)
  await expect(frame(p).locator("li")).toHaveCount(0)
  await expect(remaining(p)).toHaveText("14")
  await button(p, "下载网页").click()
  const [download] = await Promise.all([p.waitForEvent("download"), button(p, "下载 HTML").click()])
  const file = await download.path()
  expect(await readFile(file, "utf8")).toEqual(source)
  const ctx = await browser.newContext({ offline: true })
  const offline = await ctx.newPage()
  const saved = test.info().outputPath("export.html")
  await download.saveAs(saved)
  await offline.goto(pathToFileURL(saved).href)
  await offline.locator("#value").fill("离线内容")
  await offline.locator("#add").click()
  await expect(offline.locator("li")).toHaveText("离线内容")
  await ctx.close()
  await button(p, "版本记录").click()
  await p.locator(".menu button").filter({ hasText: /^v1/ }).first().click()
  await expect(frame(p).locator("li")).toHaveCount(2)
  await button(p, "清除").click()
  await button(p, "清除并关闭保存").click()
  await expect(save).toHaveAttribute("aria-checked", "false")
  await expect(frame(p).locator("li")).toHaveCount(0)
  await p.reload()
  await ready(p, 3)
  await button(p, "版本记录").click()
  await p.locator(".menu button").filter({ hasText: /^v1/ }).click()
  await expect(frame(p).locator("li")).toHaveCount(0)
  expect(posts).toBe(2)
  expect(network.join(" ")).not.toContain(local)
})

test("failed storage, oversize state, sandbox, stale source and new identity", async ({
  page: p,
  context,
}) => {
  await open(p)
  const blocked: string[] = []
  const delivered: string[] = []
  p.on("requestfailed", (r) => {
    if (r.url().includes("frame-should-not-load")) blocked.push(r.failure()?.errorText || "")
  })
  p.on("response", (r) => {
    if (r.url().includes("frame-should-not-load")) delivered.push(r.url())
  })
  await submit(p, "本机保存")
  await ready(p)
  const toggle = p.getByRole("switch")
  await expect(p.locator("#artwork")).toHaveAttribute("sandbox", "allow-scripts")
  const child = p.frames()[1]
  const isolation = await child.evaluate(async () => {
    let dom = false,
      storage = false,
      api = false
    const directives: string[] = []
    window.addEventListener("securitypolicyviolation", (e) => directives.push(e.effectiveDirective))
    try {
      void parent.document.body
      dom = true
    } catch {}
    try {
      void window.localStorage.length
      storage = true
    } catch {}
    try {
      await fetch(location.ancestorOrigins[0] + "/frame-should-not-load")
      api = true
    } catch {}
    const s = document.createElement("script")
    s.src = "https://example.invalid/frame-should-not-load.js"
    document.body.appendChild(s)
    await new Promise((resolve) => setTimeout(resolve, 250))
    return { dom, storage, api, directives }
  })
  expect(isolation).toMatchObject({ dom: false, storage: false, api: false })
  expect(isolation.directives).toEqual(expect.arrayContaining(["connect-src", "script-src-elem"]))
  await p.evaluate(() => {
    Storage.prototype.setItem = () => {
      throw new DOMException("full", "QuotaExceededError")
    }
  })
  await toggle.click()
  await expect(p.locator(".storagebar")).toContainText("无法保存")
  await expect(toggle).toHaveAttribute("aria-checked", "false")
  await p.reload()
  await ready(p)
  await toggle.click()
  await add(p, "独立保存")
  await p.frames()[1].evaluate(() => {
    const state = (window as Window & { atomState?: { write: (value: string) => void } }).atomState!
    state.write("超".repeat(13000))
  })
  await expect(p.locator(".storagebar")).toContainText("32 KiB")
  const proj = p.url()
  await p.reload()
  await ready(p)
  await expect(frame(p).locator("li")).toHaveText("独立保存")
  await p.evaluate(() => {
    const old = document.createElement("iframe")
    old.setAttribute("sandbox", "allow-scripts")
    old.srcdoc =
      "<script>parent.postMessage({channel:'retired',version:1,kind:'state',value:'[]'},'*')</script>"
    document.body.appendChild(old)
  })
  await p.waitForTimeout(120)
  await p.reload()
  await ready(p)
  await expect(frame(p).locator("li")).toHaveText("独立保存")
  await context.clearCookies()
  await p.goto(proj)
  await expect(p.locator(".notice")).toContainText("没有这个项目")
  await submit(p, "本机保存")
  await ready(p)
  await expect(frame(p).locator("li")).toHaveCount(0)
  expect(delivered).toEqual([])
  expect(blocked).toContain("csp")
})

test("acknowledgement lost, tab closes, failed before receipt, manual retry", async ({
  page: p,
  context,
}) => {
  await open(p)
  let sends = 0
  p.on("request", (r) => {
    if (r.method() === "POST" && r.url().endsWith("/runs")) sends++
  })
  await p.route(
    "**/runs",
    async (route) => {
      await route.fetch()
      await route.abort("failed")
    },
    { times: 1 },
  )
  await submit(p, "分阶段完成")
  await button(p, "查询原操作").click()
  await expect(p.locator(".saver")).toContainText(/正在|已收到/)
  const url = p.url()
  await p.close()
  const q = await context.newPage()
  await q.goto(url)
  await ready(q)
  await expect(remaining(q)).toHaveText("15")
  expect(sends).toBe(1)
  await q.route("**/runs", (route) => route.abort("failed"), { times: 1 })
  await submit(q, "修改内容")
  await button(q, "查询原操作").click()
  await button(q, "按原编号重试").click()
  await ready(q, 2)
  await expect(remaining(q)).toHaveText("14")
  await expect(q.locator(".thread .usertext")).toHaveCount(2)
})

test("network interruption during progress and stale version conflict", async ({
  page: p,
  context,
}) => {
  await open(p)
  let requests = 0
  p.on("request", (r) => {
    if (r.url().endsWith("/runs")) requests++
  })
  await submit(p, "分阶段创建")
  await expect(p.locator(".saver")).toContainText("正在规划")
  await context.setOffline(true)
  await expect(p.locator(".notice")).toContainText("进度连接暂时中断")
  await context.setOffline(false)
  await ready(p)
  const q = await context.newPage()
  await q.goto(p.url())
  await ready(q)
  await submit(q, "新版")
  await ready(q, 2)
  await submit(p, "过期草稿")
  await expect(p.locator(".notice")).toContainText("已有新版本")
  await button(p, "加载最新项目").click()
  await ready(p, 2)
  await expect(input(p)).toHaveValue("过期草稿")
  await expect(remaining(p)).toHaveText("14")
  expect(requests).toBe(2)
})

test("clarifications, unsupported actions, failures and runtime error", async ({ page: p }) => {
  await open(p)
  await submit(p, "补充规则")
  await expect(p.locator(".thread")).toContainText("按什么规则分类")
  await expect(p.locator(".thread")).toContainText("模型调用 1 次")
  await submit(p, "按时间")
  await ready(p)
  await submit(p, "只解释")
  await expect(p.locator(".notice")).toContainText("本次未生成")
  await expect(p.locator(".saver")).toHaveText("v1 已保存")
  await submit(p, "MODEL_BALANCE")
  await expect(p.locator(".thread")).toContainText("额度不足")
  await button(p, "取回原需求").click()
  await expect(input(p)).toHaveValue("MODEL_BALANCE")
  await submit(p, "已过期")
  await expect(p.locator(".thread")).toContainText("任务已结束")
  await submit(p, "运行异常")
  await expect(p.locator(".view-status")).toContainText("预览异常")
  await expect(p.locator(".saver")).toHaveText("v2 已保存")
  await button(p, "回看上一版").click()
  await expect(p.locator(".view-status")).toContainText("历史预览")
  await expect(frame(p).locator("h1")).toBeVisible()
})
for (const [width, height] of [
  [390, 844],
  [320, 568],
  [720, 450],
]) {
  test(`workspace at ${width} × ${height} with touch-sized views`, async ({ page: p }) => {
    await p.setViewportSize({ width, height })
    await open(p)
    await noOverflow(p)
    await submit(p, "第一版")
    await ready(p)
    await noOverflow(p)
    await add(p, "保留")
    await button(p, "代码").click()
    await expect(p.locator("#source")).toBeVisible()
    await button(p, "预览").click()
    await expect(frame(p).locator("li")).toHaveText("保留")
    await button(p, "对话").click()
    await submit(p, "修改标题")
    await ready(p, 2)
    await noOverflow(p)
    await add(p, "第二版输入")
    await button(p, "版本记录").click()
    await p.locator(".menu button").filter({ hasText: /^v1/ }).click()
    await expect(p.locator(".view-status")).toContainText("历史预览")
    await button(p, "恢复此版").click()
    await expect(button(p, "取消")).toBeFocused()
    await confirmRestore(p)
    await noOverflow(p)
    await expect(frame(p).locator("#value")).toBeInViewport()
    await button(p, "下载网页").click()
    await p.keyboard.press("Escape")
    await expect(button(p, "下载网页")).toBeFocused()
  })
}
