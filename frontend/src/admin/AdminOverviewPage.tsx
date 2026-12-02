import { useQuery } from "@tanstack/react-query";
import { DownloadIcon, FilesIcon, GlobeIcon, UsersIcon } from "lucide-react";
import { Area, AreaChart, Bar, BarChart, CartesianGrid, Cell, Pie, PieChart, XAxis, YAxis } from "recharts";

import { FileGlyph } from "@/components/FileGlyph";
import { PageHeader } from "@/components/PageHeader";
import { StatTile, Trend } from "@/components/StatTile";
import { StorageLedger } from "@/components/StorageLedger";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { UserAvatar } from "@/components/UserAvatar";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { api, errorMessage } from "@/lib/api";
import { formatBytes, formatWhen, KIND_LABELS, percent } from "@/lib/format";
import type { AdminStats } from "@/lib/types";

const uploadsConfig = { count: { label: "Uploads", color: "var(--chart-1)" } } satisfies ChartConfig;
const growthConfig = { total: { label: "Uploaded", color: "var(--chart-1)" } } satisfies ChartConfig;
const kindConfig = {
  image: { label: KIND_LABELS.image, color: "var(--kind-image)" },
  video: { label: KIND_LABELS.video, color: "var(--kind-video)" },
  audio: { label: KIND_LABELS.audio, color: "var(--kind-audio)" },
  document: { label: KIND_LABELS.document, color: "var(--kind-document)" },
  archive: { label: KIND_LABELS.archive, color: "var(--kind-archive)" },
  other: { label: KIND_LABELS.other, color: "var(--kind-other)" },
} satisfies ChartConfig;

// The charts draw without an entry animation. The library replays it every
// time the chart is resized, which makes the data flicker out and back in.
const dayLabel = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", timeZone: "UTC" });

function sum(values: number[]): number {
  return values.reduce((a, b) => a + b, 0);
}

export function AdminOverviewPage() {
  const stats = useQuery({ queryKey: ["admin", "stats"], queryFn: () => api<AdminStats>("/admin/stats") });

  if (stats.isPending) {
    return (
      <>
        <PageHeader title="Overview" />
        <div className="grid gap-3" role="status" aria-label="Loading overview">
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="h-28 rounded-xl" />
            ))}
          </div>
          <Skeleton className="h-80 rounded-xl" />
        </div>
      </>
    );
  }
  if (stats.isError) {
    return (
      <>
        <PageHeader title="Overview" />
        <Empty className="rounded-xl border">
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
  const counts = s.uploads_by_day.map((d) => d.count);
  const uploads30 = sum(counts);
  const thisWeek = sum(counts.slice(-7));
  const lastWeek = sum(counts.slice(-14, -7));

  // Running total of bytes uploaded across the 30 days.
  let running = 0;
  const days = s.uploads_by_day.map((d) => {
    running += d.bytes;
    return { label: dayLabel.format(new Date(d.day + "T00:00:00Z")), count: d.count, total: running };
  });
  const bytes30 = running;

  const kinds = [...s.by_kind].sort((a, b) => b.bytes - a.bytes);
  const topBytes = Math.max(...s.top_users.map((u) => u.storage_bytes), 1);

  return (
    <>
      <PageHeader title="Overview" description="Everything stored on this ByteSafe server, across all accounts." />

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatTile label="Accounts" value={s.user_count.toLocaleString()} icon={UsersIcon} note={`${s.top_users.length ? "Largest: " + s.top_users[0].name : "No uploads yet"}`} />
        <StatTile
          label="Files"
          value={s.file_count.toLocaleString()}
          icon={FilesIcon}
          note={`${s.blob_count.toLocaleString()} distinct contents`}
        />
        <StatTile
          label="Uploads this week"
          value={thisWeek.toLocaleString()}
          icon={FilesIcon}
          note={<Trend current={thisWeek} previous={lastWeek} period="vs the week before" />}
        />
        <StatTile
          label="Public links"
          value={s.public_count.toLocaleString()}
          icon={GlobeIcon}
          tone="exposed"
          note={
            <span className="inline-flex items-center gap-1">
              <DownloadIcon className="size-3" aria-hidden="true" />
              {s.total_downloads.toLocaleString()} downloads
            </span>
          }
        />
      </div>

      <section className="mt-3 overflow-hidden rounded-xl bg-ink text-ink-foreground" aria-labelledby="admin-storage">
        <div className="relative p-6">
          <div className="hatch-texture pointer-events-none absolute inset-0" aria-hidden="true" />
          <div className="relative grid items-end gap-6 md:grid-cols-[auto_1fr]">
            <div>
              <h2 id="admin-storage" className="text-sm text-ink-foreground/70">
                Saved by storing identical files once
              </h2>
              <p className="tabular mt-1 text-6xl leading-none font-semibold tracking-tight">{percent(s.saved_bytes, s.logical_bytes)}%</p>
              <p className="mt-2 text-sm text-ink-foreground/70">
                {formatBytes(s.logical_bytes)} uploaded, {formatBytes(s.physical_bytes)} kept on disk
              </p>
            </div>
            <div className="dark min-w-0">
              <StorageLedger logicalBytes={s.logical_bytes} physicalBytes={s.physical_bytes} className="[&_dt]:text-ink-foreground/70" />
            </div>
          </div>
        </div>
      </section>

      <div className="mt-3 grid gap-3 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Data uploaded</CardTitle>
            <CardDescription>
              {formatBytes(bytes30)} added over the last 30 days, shown as a running total.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {uploads30 === 0 ? (
              <p className="py-16 text-center text-sm text-muted-foreground">No uploads in the last 30 days.</p>
            ) : (
              <ChartContainer config={growthConfig} className="aspect-auto h-60 w-full">
                <AreaChart data={days} margin={{ left: 0, right: 4, top: 6 }} accessibilityLayer>
                  <defs>
                    <linearGradient id="growth-fill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="var(--color-total)" stopOpacity={0.35} />
                      <stop offset="100%" stopColor="var(--color-total)" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid vertical={false} />
                  <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={28} />
                  <YAxis tickLine={false} axisLine={false} width={62} tickFormatter={(v: number) => formatBytes(v)} />
                  <ChartTooltip cursor={false} content={<ChartTooltipContent formatter={(v) => formatBytes(Number(v))} />} />
                  <Area dataKey="total" type="monotone" stroke="var(--color-total)" strokeWidth={2} fill="url(#growth-fill)" isAnimationActive={false} />
                </AreaChart>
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
            {kinds.length === 0 ? (
              <p className="py-16 text-center text-sm text-muted-foreground">No files yet.</p>
            ) : (
              <>
                <ChartContainer config={kindConfig} className="mx-auto aspect-square h-36">
                  <PieChart accessibilityLayer>
                    <ChartTooltip content={<ChartTooltipContent nameKey="kind" hideLabel formatter={(v) => formatBytes(Number(v))} />} />
                    <Pie data={kinds} dataKey="bytes" nameKey="kind" innerRadius={42} outerRadius={68} paddingAngle={2} strokeWidth={0} isAnimationActive={false}>
                      {kinds.map((k) => (
                        <Cell key={k.kind} fill={`var(--kind-${k.kind})`} />
                      ))}
                    </Pie>
                  </PieChart>
                </ChartContainer>
                <ul className="mt-4 space-y-1.5 text-sm">
                  {kinds.map((k) => (
                    <li key={k.kind} className="flex items-center gap-2">
                      <span className="size-2.5 rounded-[3px]" style={{ background: `var(--kind-${k.kind})` }} aria-hidden="true" />
                      <span>{KIND_LABELS[k.kind] ?? k.kind}</span>
                      <span className="tabular ml-auto text-muted-foreground">
                        {k.count.toLocaleString()} · {formatBytes(k.bytes)}
                      </span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </CardContent>
        </Card>
      </div>

      <div className="mt-3 grid gap-3 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle>Uploads per day</CardTitle>
            <CardDescription>{uploads30.toLocaleString()} in the last 30 days (UTC).</CardDescription>
          </CardHeader>
          <CardContent>
            {uploads30 === 0 ? (
              <p className="py-12 text-center text-sm text-muted-foreground">No uploads yet.</p>
            ) : (
              <ChartContainer config={uploadsConfig} className="aspect-auto h-44 w-full">
                <BarChart data={days} margin={{ left: 0, right: 0, top: 4 }} accessibilityLayer>
                  <CartesianGrid vertical={false} />
                  <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={32} />
                  <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={24} />
                  <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
                  <Bar dataKey="count" fill="var(--color-count)" radius={[3, 3, 0, 0]} isAnimationActive={false} />
                </BarChart>
              </ChartContainer>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Largest accounts</CardTitle>
            <CardDescription>By total size of their files.</CardDescription>
          </CardHeader>
          <CardContent>
            {s.top_users.length === 0 ? (
              <p className="py-12 text-center text-sm text-muted-foreground">Nobody has uploaded anything yet.</p>
            ) : (
              <ul className="space-y-3">
                {s.top_users.map((u) => (
                  <li key={u.id} className="flex items-center gap-3">
                    <UserAvatar name={u.name} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-baseline justify-between gap-3 text-sm">
                        <span className="truncate font-medium">{u.name}</span>
                        <span className="tabular shrink-0 text-muted-foreground">{formatBytes(u.storage_bytes)}</span>
                      </div>
                      <div className="mt-1 h-1.5 rounded-full bg-muted" aria-hidden="true">
                        <div className="h-full rounded-full bg-primary" style={{ width: `${Math.max((u.storage_bytes / topBytes) * 100, 3)}%` }} />
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Latest uploads</CardTitle>
            <CardDescription>The newest files on the server.</CardDescription>
          </CardHeader>
          <CardContent>
            {s.recent_files.length === 0 ? (
              <p className="py-12 text-center text-sm text-muted-foreground">No files yet.</p>
            ) : (
              <ul className="-my-1.5 divide-y">
                {s.recent_files.slice(0, 5).map((f) => (
                  <li key={f.id} className="flex items-center gap-3 py-2">
                    <FileGlyph mime={f.mime_type} className="size-8 rounded-md [&_svg]:size-4" />
                    <div className="min-w-0 flex-1 leading-tight">
                      <p className="truncate text-sm font-medium">{f.filename}</p>
                      <p className="truncate text-xs text-muted-foreground">
                        {f.owner_email} · {formatWhen(f.created_at)}
                      </p>
                    </div>
                    {f.visibility === "public" && <VisibilityBadge visibility="public" />}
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
