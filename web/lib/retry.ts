import { AxiosError } from "axios"

export interface RetryOptions {
  maxAttempts?: number
  baseDelayMs?: number
  maxDelayMs?: number
  onRetry?: (attempt: number, error: unknown) => void
}

const RETRYABLE_STATUSES = new Set([400, 408, 429, 503])

export function isRetryableError(err: unknown): boolean {
  if (err instanceof AxiosError) {
    if (!err.response) return true // network error / no ack received at all
    return RETRYABLE_STATUSES.has(err.response.status) || err.response.status >= 500
  }
  return false
}

function sleep(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

// Retries fn until it resolves (an ack) or a non-retryable/exhausted failure
// is hit. Backend errors like 403/404/409/422 are treated as final since
// blindly resending them can't succeed without client-side intervention.
export async function withRetry<T>(fn: () => Promise<T>, opts: RetryOptions = {}): Promise<T> {
  const { maxAttempts = 5, baseDelayMs = 400, maxDelayMs = 8000, onRetry } = opts

  let attempt = 0
  for (;;) {
    try {
      return await fn()
    } catch (err) {
      attempt++
      if (attempt >= maxAttempts || !isRetryableError(err)) {
        throw err
      }
      onRetry?.(attempt, err)
      const delay = Math.min(maxDelayMs, baseDelayMs * 2 ** (attempt - 1))
      const jitter = delay * (0.5 + Math.random() * 0.5)
      await sleep(jitter)
    }
  }
}
