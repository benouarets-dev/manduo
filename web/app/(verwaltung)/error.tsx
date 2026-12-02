"use client"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"

export default function ErrorPage({ retry }: { retry: () => void }) {
  return (
    <Alert variant="destructive" className="max-w-xl">
      <AlertTitle>Die Daten konnten nicht geladen werden.</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <Button variant="outline" size="sm" onClick={() => retry()}>
          Erneut versuchen
        </Button>
      </AlertDescription>
    </Alert>
  )
}
