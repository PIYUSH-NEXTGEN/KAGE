import { ServiceStatus } from './components/ServiceStatus'

export default function App() {
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex w-full max-w-4xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
          <div className="flex items-center gap-2.5">
            <span
              aria-hidden="true"
              className="inline-flex h-7 w-7 items-center justify-center rounded-md bg-slate-900 text-sm font-bold text-white"
            >
              K
            </span>
            <span className="text-lg font-semibold tracking-tight text-slate-900">
              KAGE
            </span>
          </div>
          <a
            href="https://github.com/PIYUSH-NEXTGEN/KAGE"
            className="rounded text-sm font-medium text-slate-700 underline-offset-4 hover:text-slate-900 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-700"
          >
            GitHub
          </a>
        </div>
      </header>

      <main className="mx-auto w-full max-w-4xl flex-1 px-4 py-8 sm:px-6 sm:py-10">
        <div className="max-w-2xl">
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900 sm:text-3xl">
            Privacy workspace
          </h1>
          <p className="mt-2 text-base text-slate-700">
            Find and mask sensitive text before you share it. The LLM privacy
            proxy is planned for a later version.
          </p>
        </div>

        <div className="mt-8 grid gap-5">
          <section
            aria-labelledby="workspace-heading"
            className="rounded-lg border border-slate-200 bg-white p-5"
          >
            <h2
              id="workspace-heading"
              className="text-sm font-semibold tracking-wide text-slate-500 uppercase"
            >
              Workspace
            </h2>
            <div className="mt-4 rounded-md border border-dashed border-slate-300 bg-slate-50 px-5 py-8 text-center">
              <p className="font-medium text-slate-900">
                Text processing is not available yet
              </p>
              <p className="mx-auto mt-2 max-w-md text-sm text-slate-600">
                This is the V1 shell. The editor, detection, review and
                anonymization steps come in later versions. This page does not
                accept or store any text.
              </p>
            </div>
          </section>

          <ServiceStatus />
        </div>

        <p className="mt-8 border-t border-slate-200 pt-5 text-sm text-slate-600">
          KAGE can miss sensitive values and can flag harmless values. Always
          review results before sharing. It is a privacy aid, not a guarantee
          of anonymity or compliance.
        </p>
      </main>

      <footer className="border-t border-slate-200 bg-white">
        <div className="mx-auto w-full max-w-4xl px-4 py-4 text-xs text-slate-500 sm:px-6">
          KAGE · V1 skeleton · No analytics. No cookies.
        </div>
      </footer>
    </div>
  )
}
