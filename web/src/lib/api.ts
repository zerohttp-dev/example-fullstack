/**
 * Typed client for the zerohttp API.
 *
 * The generated client in `src/api` owns the wire contract: URLs, parameters,
 * bodies, response shapes, and documented errors. The runtime owns the session
 * policy that the OpenAPI document cannot express: cookie credentials, CSRF
 * bootstrap and rotation, refresh-on-401, and cross-tab refresh coordination.
 */

import { ApiError, browserRefreshCoordinator, DecodeError } from "@zerohttp/client"

import { Client, type NoteResponse, type UserResponse } from "../api/index.gen.js"

export { ApiError, DecodeError }

/** A user as returned by the API. */
export type User = UserResponse

/** A note owned by the signed-in user. */
export type Note = NoteResponse

const REFRESH_LOCK = "zerohttp-example-fullstack:refresh"
const REFRESH_MARKER = "zerohttp-example-fullstack:last-refresh"

let unauthorizedHandler: (() => void) | null = null

/**
 * Registers a callback for a session that could not be recovered: a request
 * whose refresh failed, or a retried request that still received a 401. Pass
 * null to unregister.
 */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler
}

const client = new Client({
  baseUrl: globalThis.location.origin,
  // The CSRF token is a cookie JavaScript cannot read. The runtime fetches it
  // from the endpoint, sends it on unsafe requests, and captures rotations.
  csrf: { tokenPath: "/api/csrf" },
  // A 401 on a non-auth path refreshes once and retries. The browser
  // coordinator serializes refreshes across tabs; a tab that waited for
  // another tab's refresh skips its own because cookies are shared.
  refresh: {
    path: "/api/auth/refresh",
    authPaths: ["/api/auth/"],
    coordinator: browserRefreshCoordinator({
      lockName: REFRESH_LOCK,
      storageKey: REFRESH_MARKER,
    }),
  },
  onUnauthorized: () => unauthorizedHandler?.(),
})

/** The API surface used by the app. */
export const api = {
  register(input: { name: string; email: string; password: string }): Promise<User> {
    return client.register(input)
  },

  login(input: { email: string; password: string }): Promise<User> {
    return client.login(input)
  },

  logout(): Promise<void> {
    return client.logout()
  },

  me(): Promise<User> {
    return client.me()
  },

  async listNotes(query = ""): Promise<{ notes: Note[] }> {
    const response = await client.listNotes(query ? { q: query } : undefined)
    return { notes: response.notes ?? [] }
  },

  createNote(input: { title: string; content: string }): Promise<Note> {
    return client.createNote(input)
  },

  updateNote(id: string, input: { title?: string; content?: string }): Promise<Note> {
    return client.updateNote(id, input)
  },

  deleteNote(id: string): Promise<void> {
    return client.deleteNote(id)
  },
}
