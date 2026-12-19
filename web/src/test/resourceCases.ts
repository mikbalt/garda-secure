import type { AxiosInstance, AxiosResponse } from 'axios'
import { afterEach, beforeEach, expect, it } from 'vitest'

/** One request as it reaches the wire: verb, path, query params and the decoded body (FormData as its entries). */
export interface Sent {
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  url: string
  params?: Record<string, unknown>
  body?: unknown
}

interface Reply {
  data: unknown
  headers?: Record<string, string>
}

type Case = Sent & {
  name: string
  /** Server answer; defaults to REPLY, which the call must hand back as is (r.data). */
  reply?: Reply
  result?: unknown
} & (
    | { query: () => { queryKey: readonly unknown[]; queryFn?: unknown }; key: readonly unknown[] }
    | { call: () => Promise<unknown> }
  )

const REPLY = { from: 'server' }

/** Table-driven check of a resources/<group>.ts file (TAQ-100): each factory's exact key, and the request it sends. */
export function testResource(client: AxiosInstance, cases: Case[]) {
  let sent: Sent[] = []
  let reply: Reply = { data: REPLY }
  beforeEach(() => {
    sent = []
    client.defaults.adapter = async (config) => {
      sent.push({
        method: config.method!.toUpperCase() as Sent['method'],
        url: config.url!,
        params: config.params,
        // Expected bodies are literal entries, not the form passed in, so in-place changes are caught, independent of the DOM's FormData.
        body: config.data instanceof FormData ? [...config.data.entries()] : typeof config.data === 'string' ? JSON.parse(config.data) : config.data,
      })
      return { status: 200, statusText: 'OK', data: reply.data, headers: reply.headers ?? {}, config } as AxiosResponse
    }
  })
  afterEach(() => {
    client.defaults.adapter = undefined
  })

  it.each(cases)('$name', async (c) => {
    reply = c.reply ?? { data: REPLY }
    let result: unknown
    if ('query' in c) {
      const opts = c.query()
      expect(opts.queryKey).toStrictEqual(c.key)
      result = await (opts.queryFn as () => Promise<unknown>)()
    } else {
      result = await c.call()
    }
    expect(sent).toEqual([{ method: c.method, url: c.url, params: c.params, body: c.body }])
    expect(result).toEqual('result' in c ? c.result : reply.data)
  })
}
