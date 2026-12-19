import type { AttachmentDTO } from '@/types/chat'
import { apiRequest } from './client'

export interface PresignResponse {
  attachment: AttachmentDTO
  upload_url: string
  expires_in: number
}

export function presignAttachment(
  roomId: string,
  file: Pick<File, 'name' | 'type' | 'size'>,
): Promise<PresignResponse> {
  return apiRequest<PresignResponse>(
    `/rooms/${encodeURIComponent(roomId)}/attachments/presign`,
    {
      method: 'POST',
      body: {
        filename: file.name,
        content_type: file.type || 'application/octet-stream',
        size_bytes: file.size,
      },
    },
  )
}

export function completeAttachment(attachmentId: string): Promise<AttachmentDTO> {
  return apiRequest<AttachmentDTO>(
    `/attachments/${encodeURIComponent(attachmentId)}/complete`,
    {
      method: 'POST',
    },
  )
}

export async function uploadAttachment(roomId: string, file: File): Promise<AttachmentDTO> {
  const presigned = await presignAttachment(roomId, file)
  const putRes = await fetch(presigned.upload_url, {
    method: 'PUT',
    headers: {
      'Content-Type': presigned.attachment.content_type,
    },
    body: file,
  })
  if (!putRes.ok) {
    throw new Error(`Upload failed with status ${putRes.status}`)
  }
  return completeAttachment(presigned.attachment.id)
}
