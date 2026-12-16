import { SparklesIcon } from "lucide-react"
import type { Metadata } from "next"
import { notFound } from "next/navigation"

import { SessionView } from "@/components/assistant/session-view"
import { PageHeader } from "@/components/page-header"
import { api, ApiError, type Schemas } from "@/lib/api"

export const metadata: Metadata = { title: "Auftrag" }

export default async function Page({ params }: PageProps<"/assistant/[id]">) {
  const { id } = await params
  let detail: Schemas["AssistantDetail"]
  try {
    detail = await api<Schemas["AssistantDetail"]>(
      `/v1/assistant/sessions/${encodeURIComponent(id)}`
    )
  } catch (error) {
    if (error instanceof ApiError && [400, 404].includes(error.problem.status))
      notFound()
    throw error
  }
  return (
    <>
      <PageHeader
        icon={SparklesIcon}
        title={detail.session.title}
        description="KI-Assistent · Du siehst jeden Schritt live."
      />
      <SessionView
        initial={detail}
        className="mx-auto h-[calc(100dvh-12rem)] min-h-96 max-w-2xl"
      />
    </>
  )
}
