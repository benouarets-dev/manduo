import { redirect } from "next/navigation"

export default async function Page({
  searchParams,
}: PageProps<"/invoices/recurring">) {
  const query = await searchParams
  redirect(`/invoices?view=recurring${query.new === "1" ? "&new=1" : ""}`)
}
