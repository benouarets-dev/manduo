import { download } from "@/lib/api"

export async function GET(
  request: Request,
  {
    params,
  }: RouteContext<"/portal/[slug]/documents/[id]/docuseal/[submissionId]/audit-log">
) {
  const { submissionId } = await params
  const inline = new URL(request.url).searchParams.get("inline") === "1"
  return download(
    `/v1/portal/docuseal/submissions/${encodeURIComponent(submissionId)}/audit-log${inline ? "?inline=1" : ""}`
  )
}
