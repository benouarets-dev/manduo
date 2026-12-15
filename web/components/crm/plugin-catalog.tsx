"use client"

import { ArrowUpRightIcon, PlugIcon } from "lucide-react"
import Link from "next/link"
import { useState, useTransition } from "react"
import { toast } from "sonner"

import { installCrmPlugin } from "@/components/crm/actions"
import { Button, buttonVariants } from "@/components/ui/button"
import type { Schemas } from "@/lib/api"

export function PluginCatalog({
  plugins,
}: {
  plugins: Schemas["CRMPlugin"][]
}) {
  return (
    <ul className="divide-y rounded-xl border bg-card">
      {plugins.map((plugin) => (
        <PluginItem key={plugin.key} plugin={plugin} />
      ))}
    </ul>
  )
}

function PluginItem({ plugin }: { plugin: Schemas["CRMPlugin"] }) {
  const [pending, startTransition] = useTransition()
  const [error, setError] = useState("")
  return (
    <li className="flex flex-wrap items-start gap-3 p-4 sm:items-center">
      <PlugIcon
        className="mt-0.5 size-4 shrink-0 text-muted-foreground"
        aria-hidden
      />
      <div className="min-w-0 flex-1">
        <h2 className="text-sm font-medium">{plugin.name}</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {plugin.description}
        </p>
        {error && (
          <p role="alert" className="mt-1 text-sm text-destructive">
            {error}
          </p>
        )}
      </div>
      {plugin.installed ? (
        <Link
          href={plugin.settings}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Einrichten <ArrowUpRightIcon aria-hidden />
        </Link>
      ) : (
        <Button
          size="sm"
          variant="outline"
          disabled={pending}
          onClick={() =>
            startTransition(async () => {
              const status = await installCrmPlugin(plugin.key)
              if (status.error) {
                setError(status.error)
                return
              }
              setError("")
              toast.success(`${plugin.name} installiert.`)
            })
          }
        >
          {pending ? "Installiere …" : "Installieren"}
        </Button>
      )}
    </li>
  )
}
