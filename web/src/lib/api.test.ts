import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

type ApiModule = typeof import("./api")

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers)
  if (!headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json")
  }
  return new Response(JSON.stringify(body), {
    status: 200,
    ...init,
    headers,
  })
}

function problemResponse(body: unknown, status: number, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/problem+json", ...headers },
  })
}

function requestPath(input: RequestInfo | URL): string {
  const url = input instanceof Request ? input.url : input.toString()
  const parsed = new URL(url)
  return parsed.pathname + parsed.search
}

function requestHeader(init: RequestInit | undefined, name: string): string | null {
  return new Headers(init?.headers).get(name)
}

describe("api client", () => {
  const fetchMock = vi.fn()
  let module: ApiModule

  beforeEach(async () => {
    vi.resetModules()
    module = await import("./api")
    vi.stubGlobal("fetch", fetchMock)
  })

  afterEach(() => {
    fetchMock.mockReset()
    module.setUnauthorizedHandler(null)
    localStorage.clear()
    vi.unstubAllGlobals()
  })

  it("lists notes with the query and unwraps the response", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ notes: [{ id: "1", title: "Note" }] }))

    const result = await module.api.listNotes("hello")

    expect(result.notes).toHaveLength(1)
    const [input, init] = fetchMock.mock.calls[0]
    expect(requestPath(input)).toBe("/api/notes?q=hello")
    expect(init.method).toBe("GET")
  })

  it("bootstraps CSRF and sends JSON bodies", async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(jsonResponse({ id: "1", title: "Hello" }))

    await module.api.createNote({ title: "Hello", content: "" })

    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(requestPath(fetchMock.mock.calls[0][0])).toBe("/api/csrf")
    const [input, init] = fetchMock.mock.calls[1]
    expect(requestPath(input)).toBe("/api/notes")
    expect(requestHeader(init, "X-CSRF-Token")).toBe("csrf-1")
    expect(requestHeader(init, "Content-Type")).toBe("application/json")
    expect(init.body).toBe(JSON.stringify({ title: "Hello", content: "" }))
  })

  it("refetches the CSRF token and retries after a rejection", async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(problemResponse({ title: "Forbidden", status: 403, detail: "CSRF token is invalid" }, 403))
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-2" }, { headers: { "X-CSRF-Token": "csrf-2" } }))
      .mockResolvedValueOnce(jsonResponse({ id: "1", title: "Hello" }))

    await module.api.createNote({ title: "Hello", content: "" })

    expect(fetchMock).toHaveBeenCalledTimes(4)
    const [, retryInit] = fetchMock.mock.calls[3]
    expect(requestHeader(retryInit, "X-CSRF-Token")).toBe("csrf-2")
  })

  it("refreshes the session and retries after a 401", async () => {
    fetchMock
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(jsonResponse({ notes: [] }))

    const result = await module.api.listNotes()

    expect(result.notes).toEqual([])
    expect(fetchMock).toHaveBeenCalledTimes(4)
    expect(requestPath(fetchMock.mock.calls[2][0])).toBe("/api/auth/refresh")
    expect(fetchMock.mock.calls[2][1].method).toBe("POST")
  })

  it("reports a session that cannot be recovered", async () => {
    const unauthorized = vi.fn()
    module.setUnauthorizedHandler(unauthorized)

    fetchMock
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))

    const error = await module.api.listNotes().catch((reason) => reason)

    expect(error).toBeInstanceOf(module.ApiError)
    expect(error.status).toBe(401)
    expect(unauthorized).toHaveBeenCalledOnce()
  })

  it("surfaces documented errors and decode failures", async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(
        problemResponse({ title: "Unprocessable Entity", status: 422, detail: "Validation failed" }, 422),
      )

    const loginError = await module.api
      .login({ email: "demo@example.com", password: "wrong" })
      .catch((reason) => reason)
    expect(loginError).toBeInstanceOf(module.ApiError)
    expect(loginError.status).toBe(422)
    expect(loginError.problem?.detail).toBe("Validation failed")

    fetchMock.mockResolvedValueOnce(
      new Response("not json", { status: 200, headers: { "Content-Type": "text/plain" } }),
    )
    await expect(module.api.me()).rejects.toBeInstanceOf(module.DecodeError)
  })
})
