"use client"

import { useEffect, useState } from "react"
import { AxiosError } from "axios"
import { AlertCircle } from "lucide-react"
import { User } from "@/lib/types"
import { api } from "@/lib/axios"
import { Card, CardContent } from "@/components/ui/card"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Skeleton } from "@/components/ui/skeleton"
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert"

export function ProfileCard() {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    async function fetchMe() {
      try {
        const res = await api.get<{ data: User }>("/api/me")
        if (!cancelled) setUser(res.data.data)
      } catch (err) {
        const axiosErr = err as AxiosError<{ message?: string }>
        if (!cancelled) {
          setError(axiosErr.response?.data?.message ?? "Failed to load profile")
        }
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    fetchMe()
    return () => {
      cancelled = true
    }
  }, [])

  if (loading) {
    return (
      <Card className="w-full max-w-sm">
        <CardContent className="flex items-center gap-4 p-4">
          <Skeleton className="h-12 w-12 rounded-full" />
          <div className="flex flex-col gap-2">
            <Skeleton className="h-4 w-32" />
            <Skeleton className="h-3 w-40" />
          </div>
        </CardContent>
      </Card>
    )
  }

  if (error || !user) {
    return (
      <Alert variant="destructive" className="w-full max-w-sm">
        <AlertCircle className="h-4 w-4" />
        <AlertTitle>Unable to load profile</AlertTitle>
        <AlertDescription>{error ?? "Not logged in"}</AlertDescription>
      </Alert>
    )
  }

  return (
    <Card className="w-full max-w-sm">
      <CardContent className="flex items-center gap-4 p-4">
        <Avatar className="h-12 w-12">
          <AvatarFallback className="text-lg font-semibold">
            {user.name.charAt(0).toUpperCase()}
          </AvatarFallback>
        </Avatar>
        <div className="flex flex-col">
          <span className="text-sm font-semibold text-foreground">
            {user.name}
          </span>
          <span className="text-sm text-muted-foreground">{user.email}</span>
        </div>
      </CardContent>
    </Card>
  )
}