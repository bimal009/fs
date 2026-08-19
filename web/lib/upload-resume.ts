export interface UploadResumeRecord {
  fileId: string
  fileName: string
  fileHash: string
  fileSize: number
  chunkSize: number
  totalChunks: number
  uploadedChunks: number[]
  updatedAt: number
}

const STORAGE_KEY = "dfs:uploads"

function readAll(): Record<string, UploadResumeRecord> {
  if (typeof window === "undefined") return {}
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    return raw ? JSON.parse(raw) : {}
  } catch {
    return {}
  }
}

function writeAll(all: Record<string, UploadResumeRecord>) {
  if (typeof window === "undefined") return
  window.localStorage.setItem(STORAGE_KEY, JSON.stringify(all))
}

export function getUploadRecord(fileHash: string): UploadResumeRecord | undefined {
  return readAll()[fileHash]
}

export function saveUploadRecord(record: Omit<UploadResumeRecord, "updatedAt">) {
  const all = readAll()
  all[record.fileHash] = { ...record, updatedAt: Date.now() }
  writeAll(all)
}

export function clearUploadRecord(fileHash: string) {
  const all = readAll()
  delete all[fileHash]
  writeAll(all)
}
