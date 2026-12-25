import { useEffect, useState } from 'react'
import { fetchApiHealth } from '../lib/api'

type RequestState =
  | { kind: 'loading' }
  | { kind: 'ok' }
  | { kind: 'error'; reason: 'timeout' | 'failed' }

const HEALTH_TIMEOUT_MS = 5000

export function ServiceStatus() {
  const [state, setState] = useState<RequestState>({ kind: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let active = true
    const controller = new AbortController()
    let timedOut = false
    const timer = window.setTimeout(() => {
      timedOut = true
      controller.abort()
    }, HEALTH_TIMEOUT_MS)

    fetchApiHealth(controller.signal)
      .then(() => {
        if (active) {
          setState({ kind: 'ok' })
        }
      })
      .catch(() => {
        if (active) {
          setState({ kind: 'error', reason: timedOut ? 'timeout' : 'failed' })
        }
      })
      .finally(() => {
        window.clearTimeout(timer)
      })

    return () => {
      active = false
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [attempt])

  return (
    <section
      aria-labelledby="service-status-heading"
      className="rounded-lg border border-slate-200 bg-white p-5"
    >
      <h2
        id="service-status-heading"
        className="text-sm font-semibold tracking-wide text-slate-500 uppercase"
      >
        Service status
      </h2>

      <div role="status" aria-live="polite" className="mt-3 flex items-start gap-3">
        <StatusMark state={state} />
        <div className="text-sm">
          {state.kind === 'loading' && (
            <p className="text-slate-700">Checking the Go API…</p>
          )}
          {state.kind === 'ok' && (
            <>
              <p className="font-medium text-slate-900">API connected</p>
              <p className="mt-1 text-slate-600">
                The Go API answered the health check with API version v1.
              </p>
            </>
          )}
          {state.kind === 'error' && (
            <>
              <p className="font-medium text-slate-900">
                {state.reason === 'timeout'
                  ? 'The API did not answer in time'
                  : 'The API is not reachable'}
              </p>
              <p className="mt-1 text-slate-600">
                Start the Go API on port 8080, then try again.
              </p>
            </>
          )}
        </div>
      </div>

      {state.kind === 'error' && (
        <button
          type="button"
          onClick={() => {
            setState({ kind: 'loading' })
            setAttempt((value) => value + 1)
          }}
          className="mt-4 rounded-md border border-slate-300 bg-white px-3 py-1.5 text-sm font-medium text-slate-900 hover:bg-slate-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-700"
        >
          Try again
        </button>
      )}
    </section>
  )
}

function StatusMark({ state }: { state: RequestState }) {
  if (state.kind === 'loading') {
    return (
      <span
        aria-hidden="true"
        className="mt-1.5 inline-block h-2.5 w-2.5 shrink-0 animate-pulse rounded-full bg-slate-400"
      />
    )
  }
  if (state.kind === 'ok') {
    return (
      <span
        aria-hidden="true"
        className="mt-1.5 inline-block h-2.5 w-2.5 shrink-0 rounded-full bg-emerald-600"
      />
    )
  }
  return (
    <span
      aria-hidden="true"
      className="mt-1.5 inline-block h-2.5 w-2.5 shrink-0 rounded-full bg-red-600"
    />
  )
}
