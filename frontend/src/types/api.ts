export interface ApiMeta {
  requestId?: string
  timestamp: string
}

export interface FieldError {
  field: string
  tag: string
  param?: string
  message: string
}

export interface ApiErrorDetail {
  details?: FieldError[]
}

export interface ApiResponse<T> {
  success: boolean
  code: string
  message: string
  data?: T
  error?: ApiErrorDetail
  meta: ApiMeta
}

export interface CursorData<T> {
  items: T[]
  nextCursor?: string
  hasMore: boolean
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly fieldErrors: FieldError[]
  readonly requestId?: string

  constructor(params: {
    message: string
    status: number
    code: string
    fieldErrors?: FieldError[]
    requestId?: string
  }) {
    super(params.message)
    this.name = 'ApiError'
    this.status = params.status
    this.code = params.code
    this.fieldErrors = params.fieldErrors ?? []
    this.requestId = params.requestId
  }
}
