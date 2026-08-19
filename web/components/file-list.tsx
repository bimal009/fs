"use client"

import { useEffect, useState } from "react"
import { AlertCircle } from "lucide-react"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert"
import { cn } from "@/lib/utils"
import { getDownloadUrl, listFiles } from "@/lib/upload-client"
import type { FileStatus, FileView } from "@/lib/types"

function formatSize(bytes?: number) {
  if (bytes === undefined) return "—"
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

const STATUS_STYLES: Record<FileStatus, string> = {
  pending: "text-muted-foreground",
  processing: "text-amber-600 dark:text-amber-400",
  completed: "text-emerald-600 dark:text-emerald-400",
}

interface FileListProps {
  // Bump this from a parent (e.g. after an upload completes) to refetch.
  refreshSignal?: number
}

export function FileList({ refreshSignal = 0 }: FileListProps) {
  const [files, setFiles] = useState<FileView[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    async function load() {
      try {
        const result = await listFiles()
        if (!cancelled) setFiles(result)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Failed to load files")
        }
      }
    }

    load()
    return () => {
      cancelled = true
    }
  }, [refreshSignal])

  if (error) {
    return (
      <Alert variant="destructive" className="w-full max-w-sm">
        <AlertCircle className="h-4 w-4" />
        <AlertTitle>Unable to load files</AlertTitle>
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    )
  }

  if (files === null) {
    return (
      <div className="flex w-full max-w-sm flex-col gap-2">
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-12 w-full" />
      </div>
    )
  }

  if (files.length === 0) {
    return <p className="text-sm text-muted-foreground">No files uploaded yet.</p>
  }

  return (
    <ul className="flex w-full max-w-sm flex-col gap-2">
      {files.map((file) => (
        <Card key={file.id} className="py-0">
          <CardContent className="flex items-center justify-between gap-2 p-3">
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-sm text-foreground">{file.file_name}</span>
              <span className="text-xs text-muted-foreground">{formatSize(file.size_bytes)}</span>
            </div>
            <div className="flex shrink-0 items-center gap-3">
              <span className={cn("text-xs font-medium capitalize", STATUS_STYLES[file.status])}>
                {file.status}
              </span>
              {file.status === "completed" && (
                <a
                  href={getDownloadUrl(file.id)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-xs font-medium text-primary underline-offset-4 hover:underline"
                >
                  View
                </a>
              )}
            </div>
          </CardContent>
        </Card>
      ))}
    </ul>
  )
}
