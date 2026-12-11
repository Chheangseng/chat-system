import type { ApiResponse } from '@/types/api'
import { ApiError } from '@/types/api'

const rawBaseUrl = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/+$/, '')
const API_BASE_URL = import.meta.env.DEV || !rawBaseUrl ? '/api/v1' : `${rawBaseUrl}/api/v1`
const TOKEN_STORAGE_KEY = 'chat_access_token'

let tokenProvider: () => string | null = () => {
  try {
    return localStorage.getItem(TOKEN_STORAGE_KEY)
  }
  catch {
    return null
  }
}

export function setAuthTokenProvider(provider: () => string | null): void {
  tokenProvider = provider
}

export function getAuthToken(): string | null {
  return tokenProvider()
}

export function persistAuthToken(token: string | null): void {
  try {
    if (token) {
      localStorage.setItem(TOKEN_STORAGE_KEY, token)
    }
    else {
      localStorage.removeItem(TOKEN_STORAGE_KEY)
    }
  }
  catch {
    // Ignore storage errors in restricted environments.
  }
}

const PUBLIC_AUTH_PATHS = new Set(['/auth/login', '/auth/register'])

let unauthorizedHandler: ((error: ApiError) => void) | null = null

export function setUnauthorizedHandler(handler: ((error: ApiError) => void) | null): void {
  unauthorizedHandler = handler
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  query?: Record<string, string | number | undefined | null>
  signal?: AbortSignal
  headers?: Record<string, string>
  skipAuthRedirect?: boolean
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const url = new URL(`${API_BASE_URL}${path}`, window.location.origin)
  if (options.query) {
    for (const [key, value] of Object.entries(options.query)) {
      if (value !== undefined && value !== null && value !== '') {
        url.searchParams.set(key, String(value))
      }
    }
  }

  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  }

  const token = getAuthToken()
  if (token) {
    headers.Authorization = `Bearer ${token}`
  }

  let body: string | undefined
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.body)
  }

  const response = await fetch(url.toString(), {
    method: options.method ?? 'GET',
    headers,
    body,
    signal: options.signal,
  })

  let payload: ApiResponse<T> | null = null
  try {
    payload = (await response.json()) as ApiResponse<T>
  }
  catch {
    payload = null
  }

  if (!response.ok || !payload?.success) {
    const apiError = new ApiError({
      message: payload?.message ?? `Request failed with status ${response.status}`,
      status: response.status,
      code: payload?.code ?? 'HTTP_ERROR',
      fieldErrors: payload?.error?.details,
      requestId: payload?.meta?.requestId,
    })

    if (
      response.status === 401
      && !options.skipAuthRedirect
      && !PUBLIC_AUTH_PATHS.has(path)
    ) {
      unauthorizedHandler?.(apiError)
    }

    throw apiError
  }

  return payload.data as T
}
