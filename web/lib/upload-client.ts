import { api } from "@/lib/axios";
import { withRetry } from "@/lib/retry";
import type {
  ApiResponse,
  ChunkAck,
  CompleteUploadResponse,
  FileView,
  InitUploadRequest,
  InitUploadResponse,
  UploadedChunksResponse,
} from "@/lib/types";

function unwrap<T>(body: ApiResponse<T>): T {
  if (!body.success) {
    throw new Error(body.message || body.error || "request failed");
  }
  return body.data;
}

export async function initUpload(
  req: InitUploadRequest,
): Promise<InitUploadResponse> {
  return withRetry(async () => {
    const res = await api.post<ApiResponse<InitUploadResponse>>(
      "/api/files/init",
      req,
    );
    return unwrap(res.data);
  });
}

export async function uploadChunk(
  fileId: string,
  chunkIndex: number,
  chunk: Blob,
  sha256: string,
  onRetry?: (attempt: number) => void,
): Promise<ChunkAck> {
  return withRetry(
    async () => {
      const res = await api.put<ApiResponse<ChunkAck>>(
        `/api/files/${fileId}/chunks/${chunkIndex}`,
        chunk,
        {
          headers: {
            "Content-Type": "application/octet-stream",
            "X-Chunk-SHA256": sha256,
          },
        },
      );
      return unwrap(res.data);
    },
    { onRetry },
  );
}

export async function completeUpload(
  fileId: string,
): Promise<CompleteUploadResponse> {
  return withRetry(async () => {
    const res = await api.post<ApiResponse<CompleteUploadResponse>>(
      `/api/files/${fileId}/complete`,
      {},
    );
    return unwrap(res.data);
  });
}

export async function getUploadedChunks(
  fileId: string,
): Promise<UploadedChunksResponse> {
  return withRetry(async () => {
    const res = await api.get<ApiResponse<UploadedChunksResponse>>(
      `/api/files/${fileId}/chunks`,
    );
    return unwrap(res.data);
  });
}

export async function listFiles(): Promise<FileView[]> {
  return withRetry(async () => {
    const res = await api.get<ApiResponse<FileView[]>>("/api/files");
    return unwrap(res.data) ?? [];
  });
}

export function getDownloadUrl(fileId: string): string {
  return `${process.env.NEXT_PUBLIC_API_URL}/api/files/${fileId}/download`;
}
