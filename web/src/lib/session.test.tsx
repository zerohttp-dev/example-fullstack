import { render, screen } from "@solidjs/testing-library"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

type ApiModule = typeof import("./api")
type SessionModule = typeof import("./session")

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

function problemResponse(body: unknown, status: number): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  })
}

let apiModule: ApiModule
let SessionProvider: SessionModule["SessionProvider"]
let useSession: SessionModule["useSession"]

function Probe() {
  const session = useSession()
  return (
    <>
      <span>{session.user()?.name ?? "signed out"}</span>
      <span>{session.error()}</span>
    </>
  )
}

describe("SessionProvider", () => {
  const fetchMock = vi.fn()

  beforeEach(async () => {
    vi.resetModules()
    apiModule = await import("./api")
    const sessionModule = await import("./session")
    SessionProvider = sessionModule.SessionProvider
    useSession = sessionModule.useSession
    vi.stubGlobal("fetch", fetchMock)
  })

  afterEach(() => {
    fetchMock.mockReset()
    apiModule.setUnauthorizedHandler(null)
    localStorage.clear()
    vi.unstubAllGlobals()
  })

  it("clears the user when a request reports a dead session", async () => {
    fetchMock
      // Startup: /api/me.
      .mockResolvedValueOnce(jsonResponse({ id: "1", name: "Demo User" }))
      // The request discovers the session is gone and the refresh also fails.
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))

    const view = render(() => (
      <SessionProvider>
        <Probe />
      </SessionProvider>
    ))

    expect(await screen.findByText("Demo User")).toBeTruthy()

    await expect(apiModule.api.listNotes()).rejects.toBeInstanceOf(apiModule.ApiError)

    expect(await screen.findByText("signed out")).toBeTruthy()
    expect(screen.getByText(/session has expired/i)).toBeTruthy()
    view.unmount()
  })

  it("does not report an expiry for a first-time visitor", async () => {
    fetchMock
      // Startup: no session, and the refresh cannot recover one.
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))
      .mockResolvedValueOnce(jsonResponse({ token: "csrf-1" }, { headers: { "X-CSRF-Token": "csrf-1" } }))
      .mockResolvedValueOnce(problemResponse({ title: "Unauthorized", status: 401 }, 401))

    const view = render(() => (
      <SessionProvider>
        <Probe />
      </SessionProvider>
    ))

    expect(await screen.findByText("signed out")).toBeTruthy()
    expect(screen.queryByText(/session has expired/i)).toBeNull()
    view.unmount()
  })
})
