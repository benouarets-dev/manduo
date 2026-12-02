"use client"

import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  Pie,
  PieChart,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts"

import {
  formatAxis,
  formatBucket,
  formatValue,
  otherColor,
  palette,
} from "@/components/reporting/format"
import { ChartContainer, type ChartConfig } from "@/components/ui/chart"
import type { ReportingResult, ReportingVisualization } from "@/lib/api"
import { cn } from "@/lib/utils"

const config: ChartConfig = {
  value: { label: "Wert", color: "var(--chart-1)" },
}

type Row = { key: string; label: string; value: number }

function rows(result: ReportingResult): Row[] {
  return result.points.map((p) => ({
    key: p.key,
    label:
      result.kind === "series"
        ? formatBucket(p.key, result.granularity)
        : p.label,
    value: p.value,
  }))
}

/** Höchstens fünf Kategorien farbig, der Rest wird zu „Weitere“ zusammengefasst. */
function slices(data: Row[]) {
  const sorted = [...data].filter((d) => d.value > 0)
  if (sorted.length <= palette.length) {
    return sorted.map((d, i) => ({ ...d, color: palette[i] }))
  }
  const head = sorted.slice(0, palette.length - 1)
  const rest = sorted.slice(palette.length - 1)
  return [
    ...head.map((d, i) => ({ ...d, color: palette[i] })),
    {
      key: "others",
      label: `Weitere (${rest.length})`,
      value: rest.reduce((sum, d) => sum + d.value, 0),
      color: otherColor,
    },
  ]
}

export function PanelChart({
  result,
  visualization,
  className,
}: {
  result: ReportingResult
  visualization: ReportingVisualization
  className?: string
}) {
  const data = rows(result)
  const format = (v: number) => formatValue(result.unit, v)

  if (visualization === "stat") {
    return (
      <div className={cn("flex h-full flex-col justify-center", className)}>
        <div className="text-3xl font-semibold tracking-tight tabular-nums">
          {format(result.total)}
        </div>
        {result.kind !== "value" && (
          <div className="mt-1 text-xs text-muted-foreground">
            Summe aus {data.length}{" "}
            {result.kind === "series" ? "Abschnitten" : "Kategorien"}
          </div>
        )}
      </div>
    )
  }

  if (data.length === 0 || (result.kind !== "value" && result.total === 0)) {
    return (
      <div
        className={cn(
          "flex h-full items-center justify-center text-sm text-muted-foreground",
          className
        )}
      >
        Keine Daten im gewählten Zeitraum.
      </div>
    )
  }

  if (visualization === "table") {
    return (
      <div className={cn("h-full overflow-y-auto", className)}>
        <table className="w-full text-sm">
          <tbody>
            {data.map((row) => (
              <tr key={row.key} className="border-b last:border-0">
                <td className="py-1.5 pr-3 text-muted-foreground">
                  {row.label}
                </td>
                <td className="py-1.5 text-right font-medium tabular-nums">
                  {format(row.value)}
                </td>
              </tr>
            ))}
          </tbody>
          {data.length > 1 && (
            <tfoot>
              <tr>
                <td className="pt-2 pr-3 font-medium">Gesamt</td>
                <td className="pt-2 text-right font-semibold tabular-nums">
                  {format(result.total)}
                </td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
    )
  }

  if (visualization === "pie") {
    const parts = slices(data)
    return (
      <div
        className={cn(
          "grid h-full grid-cols-1 items-center gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]",
          className
        )}
      >
        <ChartContainer
          config={config}
          className="aspect-square h-full max-h-56 w-full"
        >
          <PieChart>
            <Pie
              data={parts}
              dataKey="value"
              nameKey="label"
              innerRadius="62%"
              outerRadius="92%"
              paddingAngle={1}
              stroke="var(--card)"
              strokeWidth={2}
            >
              {parts.map((p) => (
                <Cell key={p.key} fill={p.color} />
              ))}
            </Pie>
            <Tooltip formatter={(value) => format(Number(value ?? 0))} />
          </PieChart>
        </ChartContainer>
        <ul className="space-y-1.5 text-sm">
          {parts.map((p) => (
            <li key={p.key} className="flex items-center gap-2">
              <span
                aria-hidden
                className="size-2.5 shrink-0 rounded-sm"
                style={{ background: p.color }}
              />
              <span className="min-w-0 flex-1 truncate">{p.label}</span>
              <span className="text-muted-foreground tabular-nums">
                {format(p.value)}
              </span>
            </li>
          ))}
        </ul>
      </div>
    )
  }

  const axis = {
    x: (
      <XAxis
        dataKey="label"
        tickLine={false}
        axisLine={false}
        tick={{ fontSize: 11 }}
        interval="preserveStartEnd"
        minTickGap={12}
      />
    ),
    y: (
      <YAxis
        tickLine={false}
        axisLine={false}
        width={56}
        tick={{ fontSize: 11 }}
        tickFormatter={(v: number) => formatAxis(result.unit, v)}
      />
    ),
  }
  const tooltip = (
    <Tooltip
      cursor={{ fill: "rgba(148,163,184,0.12)" }}
      formatter={(value) => [format(Number(value ?? 0)), "Wert"]}
    />
  )

  // Kategorien als liegende Balken, damit lange Namen lesbar bleiben.
  if (visualization === "bar" && result.kind === "categories") {
    return (
      <ChartContainer
        config={config}
        className={cn("aspect-auto h-full w-full", className)}
      >
        <BarChart
          data={data}
          layout="vertical"
          margin={{ top: 4, right: 12, left: 4, bottom: 0 }}
        >
          <CartesianGrid
            horizontal={false}
            strokeDasharray="3 3"
            className="stroke-border/60"
          />
          <XAxis
            type="number"
            tickLine={false}
            axisLine={false}
            tick={{ fontSize: 11 }}
            tickFormatter={(v: number) => formatAxis(result.unit, v)}
          />
          <YAxis
            type="category"
            dataKey="label"
            tickLine={false}
            axisLine={false}
            width={110}
            tick={{ fontSize: 11 }}
          />
          {tooltip}
          <Bar
            dataKey="value"
            fill="var(--color-value)"
            radius={[0, 4, 4, 0]}
            maxBarSize={22}
          />
        </BarChart>
      </ChartContainer>
    )
  }

  if (visualization === "bar") {
    return (
      <ChartContainer
        config={config}
        className={cn("aspect-auto h-full w-full", className)}
      >
        <BarChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
          <CartesianGrid
            vertical={false}
            strokeDasharray="3 3"
            className="stroke-border/60"
          />
          {axis.x}
          {axis.y}
          {tooltip}
          <Bar
            dataKey="value"
            fill="var(--color-value)"
            radius={[4, 4, 0, 0]}
            maxBarSize={32}
          />
        </BarChart>
      </ChartContainer>
    )
  }

  return (
    <ChartContainer
      config={config}
      className={cn("aspect-auto h-full w-full", className)}
    >
      <LineChart data={data} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
        <CartesianGrid
          vertical={false}
          strokeDasharray="3 3"
          className="stroke-border/60"
        />
        {axis.x}
        {axis.y}
        <Tooltip formatter={(value) => [format(Number(value ?? 0)), "Wert"]} />
        <Line
          type="monotone"
          dataKey="value"
          stroke="var(--color-value)"
          strokeWidth={2}
          dot={data.length <= 12 ? { r: 3 } : false}
          activeDot={{ r: 4 }}
        />
      </LineChart>
    </ChartContainer>
  )
}
