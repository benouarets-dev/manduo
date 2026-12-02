"use server"

import {
  ApiError,
  api,
  type Billing,
  type Invoice,
  type Project,
  type Rate,
  type Task,
  type TaskInput,
  type TimeEntry,
  type TimeInput,
  type Timer,
} from "@/lib/api"
import { revalidatePath } from "next/cache"
import type { FormState } from "@/lib/form"
import { parseDecimal } from "@/lib/money"
import { idempotency, read, submit } from "@/lib/submit"
import { berlinToIso, nextDay } from "@/lib/time"

function workModeFlags(form: FormData): {
  billable: boolean
  extraWork: boolean
} {
  const mode = String(form.get("workMode") ?? "")
  if (mode === "extra") return { billable: true, extraWork: true }
  if (mode === "non_billable") return { billable: false, extraWork: false }
  if (mode === "standard") return { billable: true, extraWork: false }
  return { billable: form.get("billable") === "on", extraWork: false }
}

const path = (id: string, ...rest: string[]) =>
  ["/v1/projects", id, ...rest]
    .map((p, i) => (i ? encodeURIComponent(p) : p))
    .join("/")

export async function createProject(_: FormState, form: FormData) {
  const values = read(form, [
    "customerId",
    "title",
    "billing",
    "externalQuoteId",
  ])
  return submit(values, () =>
    api<Project>("/v1/projects", {
      method: "POST",
      body: { ...values, externalQuoteId: values.externalQuoteId || null },
      headers: idempotency(form),
    })
  )
}

export async function createProjectFromQuote(
  quote: string,
  _: FormState,
  form: FormData
) {
  const body = read(form, ["title", "billing"])
  return submit(body, () =>
    api<Project>(`/v1/external-quotes/${encodeURIComponent(quote)}/project`, {
      method: "POST",
      body,
      headers: idempotency(form),
    })
  )
}

export async function setProjectStatus(
  id: string,
  action: "complete" | "reopen"
) {
  return submit({}, () => api<Project>(path(id, action), { method: "POST" }))
}

const taskFields = [
  "title",
  "description",
  "status",
  "priority",
  "dueDate",
  "assigneeId",
]

function taskInput(form: FormData): TaskInput {
  const values = read(form, taskFields)
  return {
    ...values,
    title: values.title,
    dueDate: values.dueDate || null,
    assigneeId: values.assigneeId || null,
    public: form.get("public") === "on",
    boardColumnId: form.get("boardColumnId") || null,
  } as TaskInput
}

export async function createTask(id: string, _: FormState, form: FormData) {
  return submit(read(form, taskFields), () =>
    api<Task>(path(id, "tasks"), {
      method: "POST",
      body: taskInput(form),
      headers: idempotency(form),
    })
  )
}

export async function updateTask(
  id: string,
  task: string,
  version: number,
  _: FormState,
  form: FormData
) {
  return submit(read(form, taskFields), () =>
    api<Task>(path(id, "tasks", task), {
      method: "PUT",
      body: taskInput(form),
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function moveTask(
  id: string,
  task: string,
  status: Task["status"],
  before: string | null,
  boardColumnId: string | null = null
) {
  return submit({}, () =>
    api<Task>(path(id, "tasks", task, "move"), {
      method: "POST",
      body: { status, before, boardColumnId },
    })
  )
}

export async function createBoardColumn(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["name", "status"])
  return submit(values, () =>
    api(path(id, "board", "columns"), {
      method: "POST",
      body: values,
      headers: idempotency(form),
    })
  )
}

export async function renameBoardColumn(
  id: string,
  column: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["name"])
  return submit(values, () =>
    api(path(id, "board", "columns", column), {
      method: "PUT",
      body: values,
    })
  )
}

export async function deleteBoardColumn(id: string, column: string) {
  return submit({}, () =>
    api(path(id, "board", "columns", column), { method: "DELETE" })
  )
}

export async function updateProject(id: string, _: FormState, form: FormData) {
  const values = read(form, [
    "title",
    "externalQuoteId",
    "budgetHours",
    "budgetEuros",
  ])
  const hoursRaw = values.budgetHours?.trim() ?? ""
  const eurosRaw = values.budgetEuros?.trim() ?? ""
  let budgetMinutes: number | null = null
  let budgetCents: number | null = null
  if (hoursRaw !== "") {
    const parsed = parseDecimal(hoursRaw, 2)
    if (parsed === null || parsed <= 0) {
      return {
        error: "Bitte prüfe die markierten Felder.",
        errors: { budgetHours: "Bitte eine positive Stundenzahl angeben." },
        values,
      }
    }
    budgetMinutes = Math.round((parsed * 60) / 100)
  }
  if (eurosRaw !== "") {
    const parsed = parseDecimal(eurosRaw, 2)
    if (parsed === null || parsed <= 0) {
      return {
        error: "Bitte prüfe die markierten Felder.",
        errors: { budgetEuros: "Bitte einen positiven Betrag angeben." },
        values,
      }
    }
    budgetCents = parsed
  }
  return submit(values, () =>
    api<Project>(path(id), {
      method: "PUT",
      body: {
        title: values.title,
        externalQuoteId: values.externalQuoteId || null,
        budgetMinutes,
        budgetCents,
      },
    })
  )
}

export async function createMilestone(
  projectId: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["title", "dueDate", "amount"])
  const amountRaw = values.amount?.trim() ?? ""
  let amountCents: number | null = null
  if (amountRaw !== "") {
    const parsed = parseDecimal(amountRaw, 2)
    if (parsed === null || parsed < 0) {
      return {
        error: "Bitte prüfe die markierten Felder.",
        errors: { amount: "Bitte Betrag mit Komma angeben, z. B. 500,00." },
        values,
      }
    }
    amountCents = parsed
  }
  return submit(values, () =>
    api(path(projectId, "milestones"), {
      method: "POST",
      body: {
        title: values.title,
        dueDate: values.dueDate || null,
        amountCents,
      },
    })
  )
}

export async function toggleMilestone(projectId: string, milestoneId: string) {
  return submit({}, () =>
    api(path(projectId, "milestones", milestoneId, "toggle"), {
      method: "POST",
    })
  )
}

export async function deleteMilestone(projectId: string, milestoneId: string) {
  return submit({}, () =>
    api(path(projectId, "milestones", milestoneId), { method: "DELETE" })
  )
}

async function saveTime(
  form: FormData,
  send: (body: TimeInput) => Promise<TimeEntry>
): Promise<FormState> {
  const values = read(form, [
    "date",
    "start",
    "end",
    "taskId",
    "description",
    "workMode",
  ])
  const { date, start, end } = values
  const startedAt = berlinToIso(date, start)
  // Ein früheres Ende liegt am Folgetag.
  const endedAt = berlinToIso(end < start ? nextDay(date) : date, end)
  if (!startedAt || !endedAt) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: { start: "Bitte Datum und Uhrzeiten angeben." },
      values,
    }
  }
  const flags = workModeFlags(form)
  const state = await submit(values, () =>
    send({
      startedAt,
      endedAt,
      taskId: values.taskId || null,
      description: values.description,
      billable: flags.billable,
      extraWork: flags.extraWork,
    })
  )
  if (state.errors?.endedAt) state.errors.end = state.errors.endedAt
  return state
}

export async function createTime(id: string, _: FormState, form: FormData) {
  return saveTime(form, (body) =>
    api(path(id, "times"), { method: "POST", body, headers: idempotency(form) })
  )
}

export async function updateTime(
  id: string,
  entry: string,
  version: number,
  _: FormState,
  form: FormData
) {
  return saveTime(form, (body) =>
    api(path(id, "times", entry), {
      method: "PUT",
      body,
      headers: { "If-Match": `"${version}"` },
    })
  )
}

export async function deleteTime(id: string, entry: string) {
  return submit({}, () =>
    api<TimeEntry>(path(id, "times", entry), { method: "DELETE" })
  )
}

export async function startTimer(id: string, _: FormState, form: FormData) {
  const { taskId, description, workMode } = read(form, [
    "taskId",
    "description",
    "workMode",
  ])
  const flags = workModeFlags(form)
  return submit({ taskId, description, workMode }, () =>
    api<Timer>(path(id, "timer"), {
      method: "POST",
      body: {
        taskId: taskId || null,
        description,
        billable: flags.billable,
        extraWork: flags.extraWork,
      },
      headers: idempotency(form),
    })
  )
}

export async function stopTimer(entryId: string, _: FormState, form: FormData) {
  const values = read(form, ["description", "workMode"])
  const flags = workModeFlags(form)
  return submit(values, () =>
    api<TimeEntry>("/v1/timer/stop", {
      method: "POST",
      body: {
        entryId,
        description: values.description,
        billable: flags.billable,
        extraWork: flags.extraWork,
      },
    })
  )
}

export async function createExtraWorkInvoiceDraft(
  projectId: string,
  options?: { completeProject?: boolean; title?: string }
): Promise<{ ok: true; invoiceId: string } | { ok: false; error: string }> {
  try {
    const invoice = await api<Invoice>(
      path(projectId, "extra-work-invoice-draft"),
      {
        method: "POST",
        body: {
          completeProject: Boolean(options?.completeProject),
          ...(options?.title?.trim() ? { title: options.title.trim() } : {}),
        },
      }
    )
    revalidatePath(`/projects/${projectId}`)
    revalidatePath("/projects")
    revalidatePath("/invoices")
    return { ok: true, invoiceId: invoice.id }
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.problem.code === "timer_running") {
        return {
          ok: false,
          error:
            "Es läuft noch eine Zeiterfassung in diesem Projekt. Bitte zuerst den Timer stoppen.",
        }
      }
      if (err.problem.code === "no_open_extra_work") {
        return {
          ok: false,
          error: "Es gibt keine offenen Zusatzleistungen zum Abrechnen.",
        }
      }
      return {
        ok: false,
        error: err.problem.title || "Rechnungsentwurf konnte nicht erstellt werden.",
      }
    }
    return {
      ok: false,
      error: "Rechnungsentwurf konnte nicht erstellt werden.",
    }
  }
}

export async function setRate(
  scope: "tenant" | "customer" | "project",
  id: string | null,
  _: FormState,
  form: FormData
): Promise<FormState> {
  const values = read(form, ["rate"])
  const text = values.rate?.trim() ?? ""
  const cents = text === "" ? null : parseDecimal(text, 2)
  if (text !== "" && cents === null) {
    return {
      error: "Bitte prüfe die markierten Felder.",
      errors: { rate: "Bitte mit Komma angeben, zum Beispiel 80,00." },
      values,
    }
  }
  const target = {
    tenant: "/v1/rate",
    customer: `/v1/customers/${encodeURIComponent(id ?? "")}/rate`,
    project: path(id ?? "", "rate"),
  }[scope]
  const state = await submit(values, () =>
    api<Rate>(target, { method: "PUT", body: { cents } })
  )
  if (state.errors?.cents) state.errors.rate = state.errors.cents
  return state
}

export async function linkProjectInvoice(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["number", "issuer"])
  return submit(values, () =>
    api<Billing>(path(id, "invoice-links"), { method: "POST", body: values })
  )
}

export async function unlinkProjectInvoice(id: string, invoiceId: string) {
  return submit({}, () =>
    api(path(id, "invoice-links", invoiceId), { method: "DELETE" })
  )
}

export async function createInstallmentDraft(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, [
    "kind",
    "title",
    "description",
    "netEuros",
    "serviceDate",
  ])
  const { netEuros, serviceDate, ...fields } = values
  const netCents = parseDecimal(netEuros, 2)
  return submit(values, () =>
    api(path(id, "installment-drafts"), {
      method: "POST",
      body: {
        ...fields,
        netCents: netCents ?? 0,
        serviceDate: serviceDate || null,
      },
      headers: idempotency(form),
    })
  )
}

export async function deleteInstallmentDraft(id: string, draftId: string) {
  return submit({}, () =>
    api(path(id, "installment-drafts", draftId), { method: "DELETE" })
  )
}

export async function recordExtraWork(
  id: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["title", "description"])
  return submit(values, () =>
    api(path(id, "extra-work"), {
      method: "POST",
      body: values,
      headers: idempotency(form),
    })
  )
}

export async function draftExtraWork(
  id: string,
  item: string,
  _: FormState,
  form: FormData
) {
  const values = read(form, ["netEuros"])
  const netCents = parseDecimal(values.netEuros, 2)
  if (netCents === null || netCents < 1 || netCents > 99999999999) {
    return {
      error: "Bitte prüfe den Nettobetrag.",
      errors: {
        netEuros: "Gib einen positiven Betrag bis 999.999.999,99 € an.",
      },
      values,
    }
  }
  return submit(values, () =>
    api(path(id, "extra-work", item, "draft"), {
      method: "POST",
      body: { netCents },
    })
  )
}
