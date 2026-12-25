export type ApiHealth = {
  status: 'ok'
  api_version: 'v1'
}

function isApiHealth(value: unknown): value is ApiHealth {
  if (typeof value !== 'object' || value === null) {
    return false
  }
  const record = value as Record<string, unknown>
  return record.status === 'ok' && record.api_version === 'v1'
}

// Empty by default: local dev uses the Vite proxy, and Docker uses nginx.
// Set VITE_API_BASE_URL when the frontend and API are on different origins.
const apiBaseUrl = (import.meta.env.VITE_API_BASE_URL ?? '')
  .trim()
  .replace(/\/+$/, '')

export async function fetchApiHealth(signal?: AbortSignal): Promise<ApiHealth> {
  const response = await fetch(`${apiBaseUrl}/api/v1/health`, {
    headers: { Accept: 'application/json' },
    signal,
  })

  if (!response.ok) {
    throw new Error(`Unexpected status ${response.status}`)
  }

  const data: unknown = await response.json()
  if (!isApiHealth(data)) {
    throw new Error('Unexpected response shape')
  }
  return data
}
