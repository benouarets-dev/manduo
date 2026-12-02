"use client"

import { RefreshCwIcon } from "lucide-react"
import { useRouter } from "next/navigation"
import { useTransition } from "react"

import { Button } from "@/components/ui/button"

export function TenantRefreshButton() {
  const router = useRouter()
  const [pending, start] = useTransition()

  return (
    <Button
      type="button"
      variant="outline"
      disabled={pending}
      onClick={() => start(() => router.refresh())}
    >
      <RefreshCwIcon className={pending ? "animate-spin" : undefined} />
      {pending ? "Aktualisiere …" : "Aktualisieren"}
    </Button>
  )
}
