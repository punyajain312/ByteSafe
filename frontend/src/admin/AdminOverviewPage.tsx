import { useQuery } from "@tanstack/react-query";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";

import { StorageLedger } from "@/components/StorageLedger";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { PageHeader } from "@/components/PageHeader";
import { api, errorMessage } from "@/lib/api";
import { formatBytes, KIND_LABELS, percent } from "@/lib/format";
import type { AdminStats } from "@/lib/types";

const chartConfig = {
  count: { label: "Uploads", color: "var(--chart-1)" },
} satisfies ChartConfig;

const dayLabel = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone: "UTC" });

function Figure({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="rounded-lg border bg-card px-4 py-3">
      <p className="text-sm text-muted-foreground">{label}</p>
      <p className="tabular mt-1 text-2xl font-semibold tracking-tight">{value}</p>
      {note && <p className="tabular mt-0.5 text-xs text-muted-foreground">{note}</p>}
    </div>
  );
}

export function AdminOverviewPage() {
  const stats = useQuery({ queryKey: ["admin", "stats"], queryFn: () => api<AdminStats>("/admin/stats") });

  if (stats.isPending) {
    return (
      <>
        <PageHeader title="Overview" />
        <div className="grid gap-4" role="status" aria-label="Loading overview">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-20" />
            ))}
          </div>
          <Skeleton className="h-72" />
        </div>
      </>
    );
  }
  if (stats.isError) {
    return (
      <>
        <PageHeader title="Overview" />
        <Empty className="rounded-lg border">
          <EmptyHeader>
            <EmptyTitle>Couldn't load the overview</EmptyTitle>
            <EmptyDescription>{errorMessage(stats.error)}</EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button variant="outline" onClick={() => stats.refetch()}>
              Try again
            </Button>
          </EmptyContent>
        </Empty>
      </>
    );
  }

  const s = stats.data;
  const uploads30 = s.uploads_by_day.reduce((sum, d) => sum + d.count, 0);
  const days = s.uploads_by_day.map((d) => ({ ...d, label: dayLabel.format(new Date(d.day + "T00:00:00Z")) }));
  const maxKind = Math.max(...s.by_kind.map((k) => k.bytes), 1);

  return (
    <>
      <PageHeader title="Overview" description="Everything stored on this ByteSafe server, across all accounts." />

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Figure label="Accounts" value={s.user_count.toLocaleString()} />
        <Figure label="Files" value={s.file_count.toLocaleString()} note={`${s.blob_count.toLocaleString()} unique contents`} />
        <Figure label="Public files" value={s.public_count.toLocaleString()} note={`${s.total_downloads.toLocaleString()} downloads`} />
        <Figure label="Uploads, last 30 days" value={uploads30.toLocaleString()} />
      </div>

      <Card className="mt-4">
        <CardHeader>
          <CardTitle>Storage</CardTitle>
          <CardDescription>
            Users have uploaded {formatBytes(s.logical_bytes)}. Storing identical files once cuts that by{" "}
            {percent(s.saved_bytes, s.logical_bytes)}%.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <StorageLedger logicalBytes={s.logical_bytes} physicalBytes={s.physical_bytes} />
        </CardContent>
      </Card>

      <div className="mt-4 grid gap-4 lg:grid-cols-[2fr_1fr]">
        <Card>
          <CardHeader>
            <CardTitle>Uploads per day</CardTitle>
            <CardDescription>Last 30 days, in UTC.</CardDescription>
          </CardHeader>
          <CardContent>
            {uploads30 === 0 ? (
              <p className="py-12 text-center text-sm text-muted-foreground">No uploads in the last 30 days.</p>
            ) : (
              <ChartContainer config={chartConfig} className="aspect-auto h-56 w-full">
                <BarChart data={days} margin={{ left: 0, right: 0, top: 4 }} accessibilityLayer>
                  <CartesianGrid vertical={false} />
                  <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={24} />
                  <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={28} />
                  <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
                  <Bar dataKey="count" fill="var(--color-count)" radius={[3, 3, 0, 0]} />
                </BarChart>
              </ChartContainer>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>By type</CardTitle>
            <CardDescription>Share of uploaded bytes.</CardDescription>
          </CardHeader>
          <CardContent>
            {s.by_kind.length === 0 ? (
              <p className="py-12 text-center text-sm text-muted-foreground">No files yet.</p>
            ) : (
              <ul className="space-y-3">
                {[...s.by_kind]
                  .sort((a, b) => b.bytes - a.bytes)
                  .map((k) => (
                    <li key={k.kind}>
                      <div className="tabular flex items-baseline justify-between gap-3 text-sm">
                        <span>{KIND_LABELS[k.kind] ?? k.kind}</span>
                        <span className="text-muted-foreground">
                          {k.count.toLocaleString()} · {formatBytes(k.bytes)}
                        </span>
                      </div>
                      <div className="mt-1 h-1.5 rounded-full bg-muted" aria-hidden="true">
                        <div className="h-full rounded-full bg-primary" style={{ width: `${Math.max((k.bytes / maxKind) * 100, 2)}%` }} />
                      </div>
                    </li>
                  ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </>
  );
}
