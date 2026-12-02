import { getPortal, load } from "@/lib/api"

export async function generateMetadata({
  params,
}: LayoutProps<"/portal/[slug]">) {
  const portal = await load(getPortal((await params).slug))
  return { title: { default: portal.name, template: `%s · ${portal.name}` } }
}

export default async function Layout({
  children,
  params,
}: LayoutProps<"/portal/[slug]">) {
  await load(getPortal((await params).slug))
  return children
}
