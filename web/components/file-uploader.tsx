"use client";

import { useRef, useState } from "react";
import { X, UploadCloud, RotateCw } from "lucide-react";
import { Card, CardContent } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import {
  CHUNK_SIZE,
  getChunk,
  hashBlob,
  hashFile,
  totalChunks as computeTotalChunks,
} from "@/lib/chunk";
import { completeUpload, initUpload, uploadChunk } from "@/lib/upload-client";
import {
  clearUploadRecord,
  getUploadRecord,
  saveUploadRecord,
} from "@/lib/upload-resume";

type UploadStatus = "hashing" | "uploading" | "done" | "error";

interface UploadItem {
  id: string;
  file: File;
  status: UploadStatus;
  progress: number;
  error?: string;
  retryToken: number;
}

const CONCURRENCY = 3;

interface FileUploaderProps {
  onUploaded?: () => void;
}

export function FileUploader({ onUploaded }: FileUploaderProps = {}) {
  const [items, setItems] = useState<UploadItem[]>([]);
  const inputRef = useRef<HTMLInputElement>(null);

  function handleFiles(fileList: FileList | null) {
    if (!fileList || fileList.length === 0) return;

    const newItems: UploadItem[] = Array.from(fileList).map((file) => ({
      id: `${file.name}-${file.size}-${Date.now()}-${Math.random().toString(36).slice(2)}`,
      file,
      status: "hashing",
      progress: 0,
      retryToken: 0,
    }));

    setItems((prev) => [...prev, ...newItems]);
    newItems.forEach((item) => void runUpload(item));
  }

  function updateItem(id: string, patch: Partial<UploadItem>) {
    setItems((prev) =>
      prev.map((item) => (item.id === id ? { ...item, ...patch } : item)),
    );
  }

  async function runUpload(item: UploadItem) {
    const { file } = item;

    try {
      updateItem(item.id, { status: "hashing", error: undefined });
      const fileHash = await hashFile(file);

      const chunkSize = CHUNK_SIZE;
      const total = computeTotalChunks(file.size, chunkSize);

      const existingRecord = getUploadRecord(fileHash);

      const init = await initUpload({
        file_name: file.name,
        file_size: file.size,
        content_type: file.type,
        chunk_size: chunkSize,
        total_chunks: total,
        file_hash: fileHash,
      });

      const uploaded = new Set<number>([
        ...init.uploaded_chunks,
        ...(existingRecord?.uploadedChunks ?? []),
      ]);

      const persist = () =>
        saveUploadRecord({
          fileId: init.file_id,
          fileName: file.name,
          fileHash,
          fileSize: file.size,
          chunkSize,
          totalChunks: init.total_chunks,
          uploadedChunks: Array.from(uploaded),
        });
      persist();

      updateItem(item.id, {
        status: "uploading",
        progress: Math.round((uploaded.size / init.total_chunks) * 100),
      });

      const pending = Array.from(
        { length: init.total_chunks },
        (_, i) => i,
      ).filter((i) => !uploaded.has(i));

      let cursor = 0;
      let firstError: unknown;

      async function worker() {
        for (;;) {
          const index = cursor++;
          if (index >= pending.length || firstError) return;

          const chunkIndex = pending[index];
          const blob = getChunk(file, chunkIndex, chunkSize);
          const sha256 = await hashBlob(blob);

          try {
            await uploadChunk(init.file_id, chunkIndex, blob, sha256);
            uploaded.add(chunkIndex);
            persist();
            updateItem(item.id, {
              progress: Math.round((uploaded.size / init.total_chunks) * 100),
            });
          } catch (err) {
            firstError = err;
            return;
          }
        }
      }

      await Promise.all(
        Array.from({ length: Math.min(CONCURRENCY, pending.length) }, worker),
      );

      if (firstError) throw firstError;

      await completeUpload(init.file_id);
      clearUploadRecord(fileHash);
      updateItem(item.id, { status: "done", progress: 100 });
      onUploaded?.();
    } catch (err) {
      updateItem(item.id, {
        status: "error",
        error: err instanceof Error ? err.message : "Upload failed",
      });
    }
  }

  function retryItem(item: UploadItem) {
    updateItem(item.id, {
      retryToken: item.retryToken + 1,
      status: "hashing",
      error: undefined,
      progress: 0,
    });
    void runUpload(item);
  }

  function removeItem(id: string) {
    setItems((prev) => prev.filter((item) => item.id !== id));
  }

  function formatSize(bytes: number) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  return (
    <div className="flex w-full max-w-sm flex-col gap-3">
      <Card
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => {
          e.preventDefault();
          handleFiles(e.dataTransfer.files);
        }}
        onClick={() => inputRef.current?.click()}
        className="cursor-pointer border-dashed transition-colors hover:bg-accent/50"
      >
        <CardContent className="flex flex-col items-center justify-center gap-1 p-6 text-center">
          <UploadCloud className="mb-1 h-6 w-6 text-muted-foreground" />
          <span className="text-sm font-medium text-foreground">
            Drag & drop files here
          </span>
          <span className="text-xs text-muted-foreground">
            or click to browse
          </span>
          <input
            ref={inputRef}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              handleFiles(e.target.files);
              e.target.value = "";
            }}
          />
        </CardContent>
      </Card>

      {items.length > 0 && (
        <ul className="flex flex-col gap-2">
          {items.map((item) => (
            <Card key={item.id} className="py-0">
              <CardContent className="flex flex-col gap-1.5 p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-sm text-foreground">
                    {item.file.name}
                  </span>
                  <div className="flex shrink-0 items-center gap-2">
                    <span className="text-xs text-muted-foreground">
                      {formatSize(item.file.size)}
                    </span>
                    {item.status === "error" && (
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-5 w-5"
                        onClick={() => retryItem(item)}
                        aria-label="Retry"
                      >
                        <RotateCw className="h-3.5 w-3.5" />
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-5 w-5"
                      onClick={() => removeItem(item.id)}
                      aria-label="Remove"
                    >
                      <X className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>

                <Progress
                  value={item.status === "hashing" ? 0 : item.progress}
                  className={cn(
                    "h-1.5",
                    item.status === "error" && "[&>div]:bg-destructive",
                  )}
                />

                <span
                  className={cn(
                    "text-xs",
                    item.status === "error"
                      ? "text-destructive"
                      : "text-muted-foreground",
                  )}
                >
                  {item.status === "hashing" && "Hashing..."}
                  {item.status === "uploading" &&
                    `Uploading... ${item.progress}%`}
                  {item.status === "done" && "Uploaded"}
                  {item.status === "error" && (item.error ?? "Failed")}
                </span>
              </CardContent>
            </Card>
          ))}
        </ul>
      )}
    </div>
  );
}
