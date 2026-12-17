"use client"

import {
  closestCorners,
  DndContext,
  DragOverlay,
  KeyboardSensor,
  MouseSensor,
  pointerWithin,
  rectIntersection,
  TouchSensor,
  useDroppable,
  useSensor,
  useSensors,
  type Announcements,
  type CollisionDetection,
  type DragEndEvent,
  type DragOverEvent,
  type KeyboardCoordinateGetter,
} from "@dnd-kit/core"
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable"
import { CSS } from "@dnd-kit/utilities"
import {
  CalendarIcon,
  EyeIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import * as React from "react"
import { toast } from "sonner"

import {
  createBoardColumn,
  createTask,
  deleteBoardColumn,
  moveTask,
  renameBoardColumn,
  updateTask,
} from "./actions"
import { TaskFields, taskStatuses } from "./fields"
import { ActionForm } from "@/components/action-form"
import { SelectField, TextField } from "@/components/field"
import { IdempotencyKey } from "@/components/idempotency-key"
import { CreateDialog } from "@/components/create-dialog"
import { priorities, PriorityTag } from "@/components/priority-tag"
import { Badge } from "@/components/ui/badge"
import { OptionSelect } from "@/components/option-select"
import { SearchField } from "@/components/search-field"
import { UserAvatar } from "@/components/user-avatar"
import type { Board as BoardData, Members, Task } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { cn } from "@/lib/utils"

type Status = Task["status"]
const statuses = Object.keys(taskStatuses) as Status[]
const taskColumn = (task: Task) => task.boardColumnId ?? task.status

type ColumnData = { id: string; name: string; status: Status; custom: boolean }

// Unter dem Zeiger liegt die Absicht; mit der Tastatur, womit sich die Karte überdeckt.
const collision: CollisionDetection = (args) => {
  const hits = args.pointerCoordinates
    ? pointerWithin(args)
    : rectIntersection(args)
  return hits.length > 0 ? closestHit(args, hits) : closestCorners(args)
}

// Karten gehen vor ihrer Spalte.
function closestHit(
  args: Parameters<CollisionDetection>[0],
  hits: ReturnType<CollisionDetection>
) {
  const cards = hits.filter(
    (hit) =>
      !args.droppableContainers.find((c) => c.id === hit.id)?.data.current
        ?.isColumn
  )
  if (cards.length > 0) return cards
  const column = hits[0]
  const inside = closestCorners({
    ...args,
    droppableContainers: args.droppableContainers.filter(
      (c) => c.data.current?.column === column.id
    ),
  })
  return inside.length > 0 ? inside.slice(0, 1) : [column]
}

// Links und rechts wechseln die Spalte, oben und unten sortieren.
const coordinates =
  (columns: ColumnData[]): KeyboardCoordinateGetter =>
  (event, args) => {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[event.code]
    if (!step) return sortableKeyboardCoordinates(event, args)
    event.preventDefault()
    const { collisionRect, droppableRects } = args.context
    if (!collisionRect) return
    const center = collisionRect.left + collisionRect.width / 2
    const current = columns.findIndex((column) => {
      const rect = droppableRects.get(column.id)
      return rect && center >= rect.left && center <= rect.right
    })
    const rect =
      columns[current + step] && droppableRects.get(columns[current + step].id)
    if (current < 0 || !rect) return
    return { x: rect.left, y: rect.top }
  }

export function Board({
  project,
  number,
  tasks: saved,
  customColumns,
  canManage,
  members,
  today,
  readOnly,
}: {
  project: string
  number: string
  tasks: Task[]
  customColumns: BoardData["columns"]
  canManage: boolean
  members: Members["items"]
  /** Heutiges Datum, vom Server: Server und Browser rendern gleich. */
  today: string
  readOnly?: boolean
}) {
  const router = useRouter()
  const columns: ColumnData[] = statuses.flatMap((status) => [
    { id: status, name: taskStatuses[status], status, custom: false },
    ...customColumns
      .filter((column) => column.status === status)
      .map((column) => ({ ...column, custom: true })),
  ])
  const [tasks, setTasks] = React.useState(saved)
  const [source, setSource] = React.useState(saved)
  const [active, setActive] = React.useState<string | null>(null)
  const [pending, start] = React.useTransition()
  const [search, setSearch] = React.useState("")
  const [assignee, setAssignee] = React.useState("")
  const [priority, setPriority] = React.useState("")
  const needle = search.trim().toLowerCase()
  const filtered = needle !== "" || assignee !== "" || priority !== ""
  const matches = (task: Task) =>
    (needle === "" ||
      `${number}-${task.number} ${task.title} ${task.description}`
        .toLowerCase()
        .includes(needle)) &&
    (assignee === "" || (task.assigneeId ?? "none") === assignee) &&
    (priority === "" || task.priority === priority)
  // Neuer Stand vom Server, aber nie mitten im Ziehen oder Speichern.
  if (source !== saved && active === null && !pending) {
    setSource(saved)
    setTasks(saved)
  }
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: 200, tolerance: 8 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: coordinates(columns),
    })
  )
  const columnOf = (id: string) => {
    const task = tasks.find((task) => task.id === id)
    return columns.find(
      (column) => column.id === (task ? taskColumn(task) : id)
    )
  }

  function moveToColumn(
    current: Task[],
    taskId: string,
    overId: string,
    column: ColumnData
  ) {
    const task = current.find((t) => t.id === taskId)
    if (!task || taskColumn(task) === column.id) return current
    const rest = current.filter((t) => t.id !== taskId)
    const index = rest.findIndex((t) => t.id === overId)
    rest.splice(index < 0 ? rest.length : index, 0, {
      ...task,
      status: column.status,
      boardColumnId: column.custom ? column.id : null,
    })
    return rest
  }

  function onDragOver({ active, over }: DragOverEvent) {
    const column = over && columnOf(String(over.id))
    if (!column) return
    setTasks((current) =>
      moveToColumn(current, String(active.id), String(over.id), column)
    )
  }

  function onDragEnd({ active, over }: DragEndEvent) {
    setActive(null)
    if (!over) {
      setTasks(saved)
      return
    }
    const target = columnOf(String(over.id))
    if (!target) {
      setTasks(saved)
      return
    }
    let next = moveToColumn(tasks, String(active.id), String(over.id), target)
    const from = tasks.findIndex((t) => t.id === active.id)
    const to = tasks.findIndex((t) => t.id === over.id)
    if (
      next === tasks &&
      from >= 0 &&
      to >= 0 &&
      taskColumn(tasks[from]) === taskColumn(tasks[to])
    ) {
      next = arrayMove(tasks, from, to)
    }
    setTasks(next)
    const moved = next.find((t) => t.id === active.id)
    if (!moved) return
    const order = (list: Task[]) =>
      list.filter((t) => taskColumn(t) === taskColumn(moved)).map((t) => t.id)
    const column = order(next)
    if (column.join() === order(saved).join()) return
    const before = column[column.indexOf(moved.id) + 1] ?? null
    start(async () => {
      const result = await moveTask(
        project,
        moved.id,
        moved.status,
        before,
        moved.boardColumnId
      )
      if (!result.ok) {
        toast.error(result.error ?? "Das hat nicht funktioniert.")
        setTasks(saved)
        router.refresh()
      }
    })
  }

  const label = (id: string | number) =>
    tasks.find((t) => t.id === id)?.title ?? ""
  const place = (id: string | number) => {
    return columnOf(String(id))?.name ?? ""
  }
  const announcements: Announcements = {
    onDragStart: ({ active }) => `${label(active.id)} aufgenommen.`,
    onDragOver: ({ active, over }) =>
      over ? `${label(active.id)} über ${place(over.id)}.` : undefined,
    onDragEnd: ({ active, over }) =>
      over
        ? `${label(active.id)} abgelegt in ${place(over.id)}.`
        : `${label(active.id)} zurückgelegt.`,
    onDragCancel: ({ active }) => `${label(active.id)} zurückgelegt.`,
  }
  const dragged = tasks.find((task) => task.id === active)
  // Gefiltert wäre die Reihenfolge unklar: dann nur bearbeiten, nicht ziehen.
  const card = {
    project,
    number,
    members,
    today,
    readOnly,
    locked: readOnly || filtered || pending,
  }

  const select = "w-auto min-w-36 flex-1 md:flex-none"
  return (
    <div className="flex flex-col gap-4">
      <div
        role="search"
        className="flex flex-col gap-2 md:flex-row"
      >
        <SearchField
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder="Aufgaben suchen …"
          aria-label="Aufgaben suchen"
        />
        <OptionSelect
          aria-label="Zuständig"
          className={select}
          value={assignee}
          onValueChange={(value) => setAssignee(value)}
        >
          <option value="">Zuständig</option>
          <option value="none">Niemand</option>
          {members.map((member) => (
            <option key={member.id} value={member.id}>
              {member.name}
            </option>
          ))}
        </OptionSelect>
        <OptionSelect
          aria-label="Priorität"
          className={select}
          value={priority}
          onValueChange={(value) => setPriority(value)}
        >
          <option value="">Priorität</option>
          {Object.entries(priorities).map(([value, text]) => (
            <option key={value} value={value}>
              {text}
            </option>
          ))}
        </OptionSelect>
      </div>
      {canManage && (
        <div>
          <CreateDialog
            compact
            trigger="Spalte hinzufügen"
            title="Neue Board-Spalte"
            action={createBoardColumn.bind(null, project)}
            submit="Anlegen"
          >
            <IdempotencyKey />
            <TextField
              name="name"
              label="Spaltenname"
              maxLength={80}
              required
            />
            <SelectField name="status" label="Aufgabenstatus">
              {statuses.map((status) => (
                <option key={status} value={status}>
                  {taskStatuses[status]}
                </option>
              ))}
            </SelectField>
          </CreateDialog>
        </div>
      )}
      <DndContext
        id={`board-${project}`}
        sensors={sensors}
        collisionDetection={collision}
        accessibility={{
          announcements,
          screenReaderInstructions: {
            draggable:
              "Leertaste nimmt die Aufgabe auf, Pfeiltasten verschieben sie, Leertaste legt sie ab, Escape bricht ab.",
          },
        }}
        onDragStart={({ active }) => setActive(String(active.id))}
        onDragOver={onDragOver}
        onDragEnd={onDragEnd}
        onDragCancel={() => {
          setActive(null)
          setTasks(saved)
        }}
      >
        <div
          className="grid auto-cols-[minmax(16rem,1fr)] grid-flow-col gap-4 overflow-x-auto pb-2"
          aria-busy={pending}
        >
          {columns.map((column) => (
            <Column
              key={column.id}
              column={column}
              canManage={canManage}
              tasks={tasks.filter(
                (task) => taskColumn(task) === column.id && matches(task)
              )}
              {...card}
            />
          ))}
        </div>
        <DragOverlay>
          {dragged && (
            <Card
              task={dragged}
              {...card}
              readOnly
              className="rotate-1 cursor-grabbing shadow-lg"
            />
          )}
        </DragOverlay>
      </DndContext>
    </div>
  )
}

type CardProps = {
  project: string
  number: string
  members: Members["items"]
  today: string
  readOnly?: boolean
  /** Nicht ziehbar. */
  locked?: boolean
}

function Column({
  column,
  canManage,
  tasks,
  ...card
}: { column: ColumnData; canManage: boolean; tasks: Task[] } & CardProps) {
  const { setNodeRef, isOver } = useDroppable({
    id: column.id,
    data: { isColumn: true },
  })
  return (
    <section aria-label={column.name} className="flex min-w-0 flex-col gap-2">
      <header className="flex h-7 items-center justify-between gap-2 px-1">
        <h3 className="flex min-w-0 items-center gap-2 text-sm font-semibold">
          <span className="truncate" title={column.name}>
            {column.name}
          </span>
          <span className="shrink-0 rounded-full bg-accent px-2 py-0.5 text-xs font-medium text-muted-foreground tabular-nums">
            {tasks.length}
          </span>
        </h3>
        <div className="flex shrink-0 items-center gap-1">
          {canManage && column.custom && (
            <>
              <CreateDialog
                icon={<PencilIcon />}
                trigger={`Spalte ${column.name} umbenennen`}
                title="Spalte umbenennen"
                action={renameBoardColumn.bind(null, card.project, column.id)}
                submit="Speichern"
              >
                <TextField
                  name="name"
                  label="Spaltenname"
                  defaultValue={column.name}
                  maxLength={80}
                  required
                />
              </CreateDialog>
              <ActionForm
                icon={<Trash2Icon />}
                submit={`Spalte ${column.name} entfernen`}
                action={deleteBoardColumn.bind(null, card.project, column.id)}
                confirm={`Die Aufgaben wechseln in „${taskStatuses[column.status]}“.`}
              />
            </>
          )}
          {!card.readOnly && (
            <CreateDialog
              icon={<PlusIcon />}
              trigger={`Aufgabe in ${column.name}`}
              title="Neue Aufgabe"
              action={createTask.bind(null, card.project)}
              submit="Anlegen"
            >
              <TaskFields
                members={card.members}
                status={column.status}
                boardColumnId={column.custom ? column.id : null}
              />
            </CreateDialog>
          )}
        </div>
      </header>
      <SortableContext
        items={tasks.map((task) => task.id)}
        strategy={verticalListSortingStrategy}
        disabled={card.locked}
      >
        <ul
          ref={setNodeRef}
          className={cn(
            // Wie die Board-Ansichten der Listen: ruhige Spalte, Rahmen nur beim Ziehen.
            "flex min-h-48 flex-1 flex-col gap-2 rounded-lg border border-transparent bg-muted/60 p-2 transition-colors",
            isOver && "border-primary"
          )}
        >
          {tasks.map((task) => (
            <SortableCard key={task.id} task={task} {...card} />
          ))}
          {tasks.length === 0 && (
            <li className="px-1 py-1.5 text-xs text-muted-foreground">
              {card.locked ? "Keine Aufgaben" : "Aufgaben hierher ziehen"}
            </li>
          )}
        </ul>
      </SortableContext>
    </section>
  )
}

function SortableCard({ task, ...card }: { task: Task } & CardProps) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: task.id, data: { column: taskColumn(task) } })
  return (
    <li
      ref={setNodeRef}
      style={{
        transform: CSS.Translate.toString(transform),
        transition,
      }}
      className={isDragging ? "opacity-40" : undefined}
    >
      <Card
        task={task}
        {...card}
        handle={card.locked ? undefined : { ...attributes, ...listeners }}
      />
    </li>
  )
}

function Card({
  task,
  project,
  number,
  members,
  today,
  readOnly,
  handle,
  className,
}: {
  task: Task
  /** Eigenschaften des ziehbaren Bereichs. */
  handle?: React.HTMLAttributes<HTMLDivElement>
  className?: string
} & CardProps) {
  const overdue =
    task.dueDate !== null && task.dueDate < today && task.status !== "done"
  return (
    <div
      className={cn(
        "group relative rounded-lg border bg-card shadow-xs transition-shadow hover:shadow-sm",
        className
      )}
    >
      <div
        {...handle}
        aria-label={handle ? task.title : undefined}
        aria-roledescription={handle ? "Verschiebbare Aufgabe" : undefined}
        className={cn(
          "flex flex-col gap-2.5 rounded-lg p-3 outline-none focus-visible:ring-2 focus-visible:ring-primary",
          handle && "cursor-grab active:cursor-grabbing"
        )}
      >
        <span className="pr-7 text-sm font-medium break-words">
          {task.title}
        </span>
        {task.description && (
          <span className="line-clamp-2 text-xs text-muted-foreground">
            {task.description}
          </span>
        )}
        <div className="flex min-h-6 flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <PriorityTag priority={task.priority} />
          <span className="font-mono">
            {number}-{task.number}
          </span>
          {task.dueDate && (
            <Badge variant={overdue ? "destructive" : "outline"}>
              <CalendarIcon aria-hidden />
              {overdue && <span className="sr-only">Überfällig seit </span>}
              {formatDate(task.dueDate)}
            </Badge>
          )}
          {task.public && (
            <Badge variant="default">
              <EyeIcon aria-hidden />
              Kundensichtbar
            </Badge>
          )}
          {task.assignee && (
            <span className="ml-auto" title={task.assignee}>
              <UserAvatar
                name={task.assignee}
                email={task.assigneeId ?? task.assignee}
                size="sm"
              />
              <span className="sr-only">Zuständig: {task.assignee}</span>
            </span>
          )}
        </div>
      </div>
      {!readOnly && (
        <div className="absolute top-1.5 right-1.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 pointer-coarse:opacity-100">
          <CreateDialog
            key={task.version}
            icon={<PencilIcon />}
            trigger={`${task.title} bearbeiten`}
            title={`${number}-${task.number}`}
            action={updateTask.bind(null, project, task.id, task.version)}
            submit="Speichern"
          >
            <TaskFields task={task} members={members} />
          </CreateDialog>
        </div>
      )}
    </div>
  )
}
