/**
 * Demo API: users and tablet accounts (F1), registered from mockPeople.ts.
 */
import { registerPeopleMocks } from '../mockPeople'
import { HttpError, Paged, on, w } from './core'

// Users, tablet accounts (F1) — see mockPeople.ts.
registerPeopleMocks({
  on,
  world: w,
  fail: (status, code, msg, field) => {
    throw new HttpError(status, code, msg, field)
  },
  paged: (rows, total) => new Paged(rows, total),
})
