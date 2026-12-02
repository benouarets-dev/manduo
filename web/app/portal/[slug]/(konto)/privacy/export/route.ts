import { download } from "@/lib/api"

export async function GET() {
  return download("/v1/portal/privacy/export")
}
