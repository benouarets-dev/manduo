"use client"

import { CalendarIcon, ArrowRightIcon } from "lucide-react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import { moveTask } from "./actions"
import { taskStatuses } from "./fields"
import { OptionSelect } from "@/components/option-select"
import { priorities, PriorityTag } from "@/components/priority-tag"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { UserAvatar } from "@/components/user-avatar"
import type { Members, Task } from "@/lib/api"
import { formatDate } from "@/lib/dates"

export type GlobalTask = Task & {
  projectId: string
  projectNumber: string
  projectTitle: string
  customer: string
}

const columns = Object.keys(taskStatuses) as Task["status"][]

export function GlobalBoard({
  tasks,
  members,
  today,
}: {
  tasks: GlobalTask[]
  members: Members["items"]
  today: string
}) {
  const router = useRouter()
  const [pending, start] = React.useTransition()
  const [search, setSearch] = React.useState("")
  const [projectFilter, setProjectFilter] = React.useState("")
  const [assignee, setAssignee] = React.useState("")
  const [priority, setPriority] = React.useState("")

  const projects = React.useMemo(() => {
    const map = new Map<string, string>()
    for (const t of tasks)
      map.set(t.projectId, `${t.projectNumber} · ${t.projectTitle}`)
    return Array.from(map.entries()).sort((a, b) =>
      a[1].localeCompare(b[1], "de")
    )
  }, [tasks])

  const needle = search.trim().toLowerCase()
  const filtered = tasks.filter(
    (t) =>
      (needle === "" ||
        `${t.projectNumber}-${t.number} ${t.title} ${t.projectTitle} ${t.customer}`
          .toLowerCase()
          .includes(needle)) &&
      (projectFilter === "" || t.projectId === projectFilter) &&
      (assignee === "" ||
        (assignee === "none"
          ? t.assigneeId === null
          : t.assigneeId === assignee)) &&
      (priority === "" || t.priority === priority)
  )

  function advance(task: GlobalTask) {
    const idx = columns.indexOf(task.status)
    const next = columns[idx + 1]
    if (!next) return
    start(async () => {
      const result = await moveTask(task.projectId, task.id, next, null)
      if (result.ok) router.refresh()
      else
        toast.error(result.error ?? "Aufgabe konnte nicht verschoben werden.")
    })
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Aufgaben, Projekte oder Kunden durchsuchen …"
          className="w-full sm:max-w-xs"
        />
        <OptionSelect
          aria-label="Projekt filtern"
          value={projectFilter}
          onValueChange={(value) => setProjectFilter(value)}
        >
          <option value="">Alle Projekte</option>
          {projects.map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </OptionSelect>
        <OptionSelect
          aria-label="Zuständig filtern"
          value={assignee}
          onValueChange={(value) => setAssignee(value)}
        >
          <option value="">Alle Zuständigen</option>
          <option value="none">Nicht zugewiesen</option>
          {members.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
            </option>
          ))}
        </OptionSelect>
        <OptionSelect
          aria-label="Priorität filtern"
          value={priority}
          onValueChange={(value) => setPriority(value)}
        >
          <option value="">Alle Prioritäten</option>
          {Object.entries(priorities).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </OptionSelect>
      </div>
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        {columns.map((status) => {
          const col = filtered.filter((t) => t.status === status)
          return (
            <section
              key={status}
              aria-label={taskStatuses[status]}
              className="flex min-w-0 flex-col gap-2"
            >
              <header className="flex h-7 items-center justify-between gap-2 px-1">
                <h3 className="text-sm font-semibold">
                  {taskStatuses[status]}
                </h3>
                <Badge variant="secondary" className="tabular-nums">
                  {col.length}
                </Badge>
              </header>
              <div className="min-h-48 flex-1 rounded-2xl border bg-muted/30 p-3">
                {col.length === 0 ? (
                  <p className="py-6 text-center text-xs text-muted-foreground">
                    Keine Aufgaben
                  </p>
                ) : (
                  <ul className="flex flex-col gap-2">
                    {col.map((task) => {
                      const overdue =
                        task.dueDate !== null &&
                        task.status !== "done" &&
                        task.dueDate < today
                      return (
                        <li
                          key={task.id}
                          className="flex flex-col gap-2 rounded-xl border bg-card p-3 shadow-xs"
                        >
                          <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                            <Link
                              href={`/projects/${task.projectId}`}
                              className="truncate font-mono text-kumo-link hover:underline"
                            >
                              {task.projectNumber}-{task.number} ·{" "}
                              {task.projectTitle}
                            </Link>
                          </div>
                          <p className="text-sm font-medium">{task.title}</p>
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <PriorityTag priority={task.priority} />
                              {task.dueDate && (
                                <Badge
                                  variant={overdue ? "destructive" : "outline"}
                                >
                                  <CalendarIcon aria-hidden />
                                  {formatDate(task.dueDate)}
                                </Badge>
                              )}
                            </div>
                            <div className="flex items-center gap-1.5">
                              {task.assignee && (
                                <UserAvatar
                                  name={task.assignee}
                                  email={task.assignee}
                                />
                              )}
                              {status !== "done" && (
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="icon-xs"
                                  disabled={pending}
                                  title="In nächste Spalte verschieben"
                                  aria-label="In nächste Spalte verschieben"
                                  onClick={() => advance(task)}
                                >
                                  <ArrowRightIcon aria-hidden />
                                </Button>
                              )}
                            </div>
                          </div>
                        </li>
                      )
                    })}
                  </ul>
                )}
              </div>
            </section>
          )
        })}
      </div>
    </div>
  )
}
