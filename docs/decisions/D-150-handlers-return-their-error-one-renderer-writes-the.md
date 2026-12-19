---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-150 - Handlers return their error; one renderer writes the response (TAQ-76)
- **Status.** accepted (2026-12-19).
- **Context.** Each handler called `h.fail(c, err)` and the Fiber `ErrorHandler` shaped errors that escaped on its own,
  with two copies of the 5xx body and log line.
- **Decision.** A handler (or route middleware) just `return`s its error. `renderError` in `handler/handler.go` is the only
  renderer: `service.Error` with its status, code and field; repository not-found and pg constraint errors; Fiber 4xx with a
  fixed text; anything else a logged 5xx with the generic body and the request id. It runs as the innermost `/api/v1`
  middleware (`renderErrors`), so audit, the auth-failure limit and tablet sync see the final status; the app
  `ErrorHandler` calls it for everything else. Bodies with extra fields (`retry_after`, `attempts_left`, `reason`, ...)
  are still written by their handler. Status codes and bodies are unchanged; golden tests pin one per status class.
- **References.** `backend/internal/handler/{handler,app}.go`, `backend/internal/handler/error_render_test.go`.
