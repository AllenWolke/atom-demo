import { test, expect, type APIRequestContext } from "@playwright/test"
import { readFileSync } from "node:fs"
import { randomUUID, createHash } from "node:crypto"
import { parse } from "yaml"
import Ajv2020 from "ajv/dist/2020"
import addFormats from "ajv-formats"

const api = parse(readFileSync("../docs/contracts/openapi.yaml", "utf8"))
const ajv = new Ajv2020({ strict: false, allErrors: true })
addFormats(ajv)
const origin = "http://localhost:8787"
const definitions = JSON.parse(
  JSON.stringify(api.components.schemas).replaceAll("#/components/schemas/", "#/$defs/"),
)
const seen = new Set<string>()
function resolveResponse(obj: Record<string, string>) {
  return obj.$ref ? api.components.responses[obj.$ref.split("/").at(-1)!] : obj
}
function validate(schema: object, value: unknown) {
  const contract = JSON.parse(JSON.stringify(schema).replaceAll("#/components/schemas/", "#/$defs/"))
  const check = ajv.compile({ $defs: definitions, ...contract })
  expect(check(value), JSON.stringify(check.errors)).toBeTruthy()
}
async function verify(
  ctx: APIRequestContext,
  method: "GET" | "POST",
  path: string,
  expected: number,
  data?: object | string,
  headers: Record<string, string> = {},
) {
  const specPath = Object.keys(api.paths).find((p) =>
    new RegExp("^" + p.replace(/\{\w+\}/g, "[^/]+") + "$").test(path),
  )!
  const spec = api.paths[specPath][method.toLowerCase()]
  expect(spec).toBeDefined()
  if (expected < 300 && spec.requestBody)
    validate(spec.requestBody.content["application/json"].schema, data)
  const response = await ctx.fetch(path, {
    method,
    data,
    headers: { "content-type": "application/json", origin, ...headers },
  })
  expect(response.status(), method + " " + path).toBe(expected)
  const result = await response.json()
  const schema = resolveResponse(spec.responses[String(expected)])
  expect(schema).toBeDefined()
  validate(schema.content["application/json"].schema, result)
  seen.add(spec.operationId)
  const h = response.headers()
  expect(h["content-type"]).toMatch(/^application\/json/)
  expect(h["cache-control"]).toBe("no-store")
  expect(h["x-request-id"]).toMatch(/^[a-f0-9-]{36}$/)
  if (data && typeof data === "object" && "requestId" in data && expected < 300)
    expect(h["x-request-id"]).toBe(data.requestId)
  if (expected >= 400) expect(result.requestId).toBe(h["x-request-id"])
  if (expected === 429) expect(Number(h["retry-after"])).toBeGreaterThan(0)
  if (path === "/api/session" && result.newVisitor)
    expect(h["set-cookie"]).toMatch(/^__Host-atom_sid=[^;]+; Path=\/;.*HttpOnly; Secure; SameSite=Lax/)
  return result
}

test("OpenAPI 3.1 • all 10 operations, replay, quota, error and isolation", async ({
  request: r,
  playwright,
}) => {
  const root = "/api/projects",
    sess = "/api/session"
  const get = (path: string, code = 200) => verify(r, "GET", path, code)
  const post = (path: string, data: object | string, code: number, headers?: Record<string, string>) =>
    verify(r, "POST", path, code, data, headers)
  await get("/healthz")
  await get("/readyz")
  await get(root, 401)
  await post(sess, {}, 403, { origin: "https://example.invalid" })
  await post(sess, {}, 415, { "content-type": "text/plain" })
  await post(sess, { unknown: true }, 400)
  await post(sess, "{", 400)
  await post(sess, { a: "z".repeat(16385) }, 413)
  expect((await post(sess, {}, 200)).newVisitor).toBe(true)
  expect((await post(sess, {}, 200)).newVisitor).toBe(false)
  expect((await get(root)).items).toHaveLength(0)
  const make = { requestId: randomUUID(), name: "我的工具" }
  await post(root, { ...make, other: true }, 400)
  await post(root, { requestId: randomUUID(), Name: "字段大小写" }, 400)
  await post(root, `{"requestId":"${randomUUID()}","name":"one","name":"two"}`, 400)
  await post(root, { ...make, name: "花".repeat(61) }, 400)
  const p = await post(root, make, 201)
  expect((await post(root, make, 200)).id).toBe(p.id)
  await post(root, { ...make, name: "重复编号" }, 409)
  const path = root + "/" + p.id,
    runs = path + "/runs",
    versions = path + "/versions/",
    restore = path + "/restore"
  expect((await get(path)).project.currentVersion).toBe(0)
  await get(root + "/bad", 400)
  await get(versions + "1", 404)
  await get(versions + "0", 400)
  const runReq = { requestId: randomUUID(), prompt: "新建作品", baseVersion: 0 }
  await post(runs, { ...runReq, prompt: "  " }, 400)
  await post(runs, { ...runReq, prompt: "🌿".repeat(2001) }, 400)
  await post(runs, { ...runReq, baseVersion: null }, 400)
  await post(runs, { ...runReq, baseVersion: 1 }, 409)
  await post(runs, runReq, 415, { "content-type": "text/plain" })
  await post(runs, { ...runReq, prompt: "x".repeat(17000) }, 413)
  const first = await post(runs, runReq, 202)
  expect((await post(runs, runReq, 200)).id).toBe(first.id)
  async function finish(id: string) {
    for (let i = 0; i < 30; i++) {
      const current = await get(runs + "/" + id)
      if (current.finishedAt) return current
      await new Promise((resolve) => setTimeout(resolve, 130))
    }
    throw Error("test generation timeout")
  }
  const done = await finish(first.id)
  expect(done.status).toBe("saved")
  expect(done.modelCalls).toBe(2)
  expect((await post(runs, runReq, 200)).id).toBe(first.id)
  const v1 = await get(versions + "1")
  expect(createHash("sha256").update(v1.html).digest("hex")).toBe(v1.contentHash)
  await post(runs, { ...runReq, requestId: randomUUID() }, 409)
  const v2 = await post(
    runs,
    { ...runReq, requestId: randomUUID(), prompt: "调整标题", baseVersion: 1 },
    202,
  )
  expect((await finish(v2.id)).resultVersion).toBe(2)
  const back = { requestId: randomUUID(), baseVersion: 2, targetVersion: 1 }
  await post(restore, { ...back, targetVersion: 2 }, 400)
  expect((await post(restore, back, 201)).contentHash).toBe(v1.contentHash)
  expect((await post(restore, back, 200)).number).toBe(3)
  await post(restore, { ...back, requestId: randomUUID() }, 409)
  expect((await get(path)).versions).toHaveLength(3)
  expect((await post(sess, {}, 200)).quota.remaining).toBe(14)
  const other = await playwright.request.newContext({ baseURL: origin })
  await verify(other, "POST", sess, 200, {})
  expect((await verify(other, "GET", root, 200)).items).toHaveLength(0)
  await verify(other, "GET", path, 404)
  await verify(other, "GET", runs + "/" + first.id, 404)
  await verify(other, "GET", versions + "1", 404)
  await verify(other, "POST", runs, 404, runReq)
  await verify(other, "POST", restore, 404, back)
  await other.dispose()
  for (const [prompt, status] of [
    ["补充规则", "needs_input"],
    ["只解释", "unsupported"],
    ["缺字段", "failed"],
    ["MODEL_AUTH", "failed"],
    ["MODEL_TIMEOUT", "failed"],
    ["已过期", "interrupted"],
  ]) {
    const result = await finish(
      (await post(runs, { requestId: randomUUID(), baseVersion: 3, prompt }, 202)).id,
    )
    expect(result.status).toBe(status)
    expect(result.modelCalls).toBe(1)
  }
  expect((await post(sess, {}, 200)).quota.remaining).toBe(8)
  for (let i = 9; i <= 16; i++) {
    const next = { requestId: randomUUID(), baseVersion: 3, prompt: "只解释" }
    const job = await post(runs, next, 202)
    expect((await finish(job.id)).status).toBe("unsupported")
    expect((await post(sess, {}, 200)).quota.remaining).toBe(16 - i)
    if (i === 16) expect((await post(runs, next, 200)).id).toBe(job.id)
  }
  const p3 = { requestId: randomUUID(), baseVersion: 3, prompt: "继续修改" }
  expect((await post(runs, p3, 429)).code).toBe("DAILY_LIMIT")
  expect((await get(path)).runs).toHaveLength(16)
  expect((await post(restore, { ...back, requestId: randomUUID(), baseVersion: 3 }, 201)).number).toBe(4)
  expect((await get(versions + "4")).html).toBe(v1.html)
  await verify(r, "GET", root, 401, undefined, { cookie: "__Host-atom_sid=expired" })
  expect(seen.size).toBe(10)
})
