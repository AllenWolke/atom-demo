import { test, expect, chromium, type Locator } from "@playwright/test"
import { mkdir, writeFile } from "node:fs/promises"
import path from "node:path"

const sizes = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "phone", width: 390, height: 844 },
  { name: "small", width: 320, height: 568 },
  { name: "zoom", width: 1440, height: 900 },
]

for (const size of sizes) {
  test("keyboard journey " + size.name, async ({ browser, baseURL }, testInfo) => {
    test.setTimeout(90000)
    const zoom = size.name === "zoom"
    const profile = testInfo.outputPath("zoom-profile")
    if (zoom) {
      // Native page zoom has a different layout and focus behavior from pinch zoom.
      const level = Math.log(2) / Math.log(1.2)
      await mkdir(path.join(profile, "Default"), { recursive: true })
      await writeFile(
        path.join(profile, "Default", "Preferences"),
        JSON.stringify({
          // Chromium uses "x" for the default storage partition.
          partition: { default_zoom_level: { x: level } },
        }),
      )
    }
    const ctx = zoom
      ? await chromium.launchPersistentContext(profile, {
          channel: process.env.PW_CHANNEL || "chrome",
          headless: true,
          viewport: null,
          args: ["--window-size=1440,900", "--force-device-scale-factor=1"],
        })
      : await browser.newContext({ viewport: { width: size.width, height: size.height } })
    const p = ctx.pages()[0] || (await ctx.newPage())
    const button = (name: string) => p.getByRole("button", { name, exact: true })
    const ask = p.locator("#ask")
    const frame = p.frameLocator("#artwork")
    const status = p.locator(".view-status")
    const snap = async (step: string) => {
      const w = await p.evaluate(
        () =>
          Math.max(document.documentElement.scrollWidth, document.body.scrollWidth) - innerWidth,
      )
      expect(w, "horizontal overflow at " + step).toBeLessThanOrEqual(1)
      if (process.env.ATOM_CAPTURE === "1") {
        await p.screenshot({ path: testInfo.outputPath(step + ".png"), animations: "disabled" })
      }
    }
    const move = async (target: Locator) => {
      await expect(target).toBeVisible()
      for (let n = 0; n < 60; n++) {
        if (await target.evaluate((el) => el.matches(":focus"))) {
          await expect(target).toBeInViewport()
          return
        }
        await p.keyboard.press("Tab")
      }
      throw Error("Cannot reach " + target.toString() + " by Tab")
    }
    const activate = async (target: Locator) => {
      await move(target)
      await p.keyboard.press("Enter")
    }
    const send = async (text: string) => {
      if (!(await ask.isVisible())) await activate(button("对话"))
      await move(ask)
      await p.keyboard.press("ControlOrMeta+a")
      await p.keyboard.insertText(text)
      await p.keyboard.press("Enter")
    }
    const ready = async (n: number) => {
      await expect(status).toHaveText("v" + n + " · 预览已加载")
      await expect(frame.getByRole("heading").first()).toBeVisible()
    }
    const history = async () => {
      await activate(button("版本记录"))
      await activate(p.locator(".menu button").filter({ hasText: /^v1\D/ }).first())
      await expect(status).toContainText("历史预览")
    }
    try {
      await p.goto(baseURL + "/")
      await expect(p.locator(".quota strong")).toHaveText("16")
      const metrics = await p.evaluate(() => [
        outerWidth,
        outerHeight,
        innerWidth,
        innerHeight,
        devicePixelRatio,
        visualViewport?.scale,
      ])
      console.log(size.name, "outer, inner, DPR, visual scale", metrics.join(" "))
      if (zoom) {
        expect(metrics[4]).toBe(2)
        expect(metrics[5]).toBe(1)
        expect(metrics[2]).toBeLessThanOrEqual(721)
      }
      await snap("home")
      await send("补充规则")
      await expect(p.locator(".thread")).toContainText("按什么规则分类")
      await snap("clarification")
      await send("按时间")
      await ready(1)
      await move(frame.getByLabel("名称"))
      await p.keyboard.insertText("周末读书")
      await activate(frame.getByRole("button", { name: "添加" }))
      await expect(frame.locator("li")).toHaveText("周末读书")
      await snap("first")
      await activate(button("代码"))
      await expect(p.locator("#source")).toBeVisible()
      await snap("source")
      await activate(button("预览"))
      await expect(frame.locator("li")).toHaveText("周末读书")
      await send("标题改一下")
      await ready(2)
      await history()
      await activate(button("恢复此版"))
      await expect(button("取消")).toBeFocused()
      await snap("dialog")
      await p.keyboard.press("Escape")
      await expect(button("恢复此版")).toBeFocused()
      await activate(button("恢复此版"))
      await activate(button("确认恢复"))
      await ready(3)
      await snap("restored")
      await activate(button("下载网页"))
      await p.keyboard.press("Escape")
      await expect(button("下载网页")).toBeFocused()
      await send("运行异常")
      await expect(status).toContainText("预览异常")
      await snap("failure")
      await activate(button("回看上一版"))
      await expect(status).toContainText("历史预览")
      await snap("return")
    } catch (e) {
      await p.screenshot({ path: testInfo.outputPath("focus-failure.png") }).catch(() => {})
      throw e
    } finally {
      await ctx.close()
    }
  })
}
