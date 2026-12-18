"use client"

import { Bar, BarChart, CartesianGrid, Tooltip, XAxis, YAxis } from "recharts"

import { ChartContainer, type ChartConfig } from "@/components/ui/chart"
import { formatCents } from "@/lib/money"

const customerChartConfig: ChartConfig = {
  revenue: { label: "Umsatz", color: "#4338ca" },
  paid: { label: "Bezahlt", color: "#10b981" },
}

function formatAxisEuro(euros: number): string {
  const abs = Math.abs(euros)
  const sign = euros < 0 ? "−" : ""
  if (abs >= 1_000) {
    const k = abs / 1_000
    return `${sign}${Number.isInteger(k) ? k : k.toFixed(1).replace(".", ",")}k €`
  }
  return `${sign}${Math.round(abs)} €`
}

/** Umsatz und Zahlungen je Monat (Reiter „Analysen“ auf der Kundenseite). */
export function CustomerRevenueChart({
  data,
}: {
  data: { label: string; revenue: number; paid: number }[]
}) {
  return (
    <ChartContainer config={customerChartConfig} className="h-[240px] w-full">
      <BarChart data={data} barGap={4}>
        <CartesianGrid
          vertical={false}
          strokeDasharray="3 3"
          className="stroke-border/60"
        />
        <XAxis
          dataKey="label"
          tickLine={false}
          axisLine={false}
          tick={{ fontSize: 12 }}
        />
        <YAxis
          tickLine={false}
          axisLine={false}
          width={56}
          tick={{ fontSize: 11 }}
          tickFormatter={formatAxisEuro}
        />
        <Tooltip
          formatter={(value, name) => [
            formatCents(Math.round(Number(value ?? 0) * 100)),
            name === "revenue" ? "Umsatz" : "Bezahlt",
          ]}
        />
        <Bar
          dataKey="revenue"
          fill="#4338ca"
          radius={[4, 4, 0, 0]}
          maxBarSize={26}
        />
        <Bar
          dataKey="paid"
          fill="#10b981"
          radius={[4, 4, 0, 0]}
          maxBarSize={26}
        />
      </BarChart>
    </ChartContainer>
  )
}
