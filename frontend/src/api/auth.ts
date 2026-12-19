import type { AuthResponse, UpdateMeRequest, UserDTO, WSTicketResponse } from '@/types/chat'
import { apiRequest } from './client'

export interface LoginPayload {
  username: string
  password: string
}

export interface RegisterPayload {
  username: string
  name?: string
  email: string
  password: string
}

export function login(payload: LoginPayload): Promise<AuthResponse> {
  return apiRequest<AuthResponse>('/auth/login', {
    method: 'POST',
    body: payload,
  })
}

export function register(payload: RegisterPayload): Promise<AuthResponse> {
  return apiRequest<AuthResponse>('/auth/register', {
    method: 'POST',
    body: payload,
  })
}

export function refreshSession(refreshToken: string): Promise<AuthResponse> {
  return apiRequest<AuthResponse>('/auth/refresh', {
    method: 'POST',
    body: { refresh_token: refreshToken },
    skipAuthRedirect: true,
  })
}

export function issueWSTicket(): Promise<WSTicketResponse> {
  return apiRequest<WSTicketResponse>('/auth/ws-ticket', {
    method: 'POST',
  })
}

export function fetchMe(signal?: AbortSignal): Promise<UserDTO> {
  return apiRequest<UserDTO>('/users/me', {
    method: 'GET',
    signal,
  })
}

export function updateMe(payload: UpdateMeRequest): Promise<UserDTO> {
  return apiRequest<UserDTO>('/users/me', {
    method: 'PATCH',
    body: payload,
  })
}
