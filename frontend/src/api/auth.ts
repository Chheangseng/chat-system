import type { AuthResponse, UpdateMeRequest, UserDTO } from '@/types/chat'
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
