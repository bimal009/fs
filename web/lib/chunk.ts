import { sha256 } from "js-sha256";

export const CHUNK_SIZE = 1 * 1024 * 1024;

const HASH_WINDOW = 8 * 1024 * 1024;

export function totalChunks(fileSize: number, chunkSize: number = CHUNK_SIZE) {
  return Math.max(1, Math.ceil(fileSize / chunkSize));
}

export function getChunk(
  file: File,
  index: number,
  chunkSize: number = CHUNK_SIZE,
): Blob {
  const start = index * chunkSize;
  const end = Math.min(start + chunkSize, file.size);
  return file.slice(start, end);
}

async function sha256Hex(data: ArrayBuffer): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", data);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

export async function hashBlob(blob: Blob): Promise<string> {
  return sha256Hex(await blob.arrayBuffer());
}

export async function hashFile(file: File): Promise<string> {
  const hasher = sha256.create();

  for (let offset = 0; offset < file.size; offset += HASH_WINDOW) {
    const slice = file.slice(offset, Math.min(offset + HASH_WINDOW, file.size));
    hasher.update(await slice.arrayBuffer());
  }

  return hasher.hex();
}
