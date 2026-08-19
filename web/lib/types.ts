export interface User {
  id: string
  name: string
  email: string
  avatarUrl?: string
  createdAt: string
}

export interface ApiResponse<T> {
  success: boolean
  message: string
  error?: string
  data: T
}

export type FileStatus = "pending" | "processing" | "completed"

export interface InitUploadRequest {
  file_name: string
  file_size: number
  content_type: string
  chunk_size: number
  total_chunks: number
  file_hash: string
}

export interface InitUploadResponse {
  file_id: string
  status: FileStatus
  chunk_size: number
  total_chunks: number
  uploaded_chunks: number[]
}

export interface ChunkAck {
  file_id: string
  chunk_index: number
  received: boolean
  replicas: number
}

export interface CompleteUploadResponse {
  file_id: string
  status: FileStatus
  total_chunks: number
  sha256: string
}

export interface UploadedChunksResponse {
  file_id: string
  total_chunks: number
  uploaded_chunks: number[]
}

export interface FileView {
  id: string
  file_name: string
  mime_type?: string
  size_bytes?: number
  status: FileStatus
  sha256?: string
  total_chunks?: number
  error_message?: string
  created_at: string
  updated_at: string
}