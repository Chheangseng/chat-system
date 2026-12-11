import type { ApiResponse } from '@/types/api'
import { ApiError } from '@/types/api'

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? '/api/v1'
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

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  query?: Record<string, string | number | undefined | null>
  signal?: AbortSignal
  headers?: Record<string, string>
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
    throw new ApiError({
      message: payload?.message ?? `Request failed with status ${response.status}`,
      status: response.status,
      code: payload?.code ?? 'HTTP_ERROR',
      fieldErrors: payload?.error?.details,
      requestId: payload?.meta?.requestId,
    })
  }

  return payload.data as T
}
