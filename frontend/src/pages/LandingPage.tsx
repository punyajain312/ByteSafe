import {
  FingerprintIcon,
  GaugeIcon,
  GlobeIcon,
  KeyRoundIcon,
  LayersIcon,
  ShieldCheckIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import { useRef, useState, type CSSProperties } from "react";
import { Link } from "react-router-dom";

import { useAuth } from "@/auth/context";
import { useDemoLogin } from "@/auth/useDemoLogin";
import { Logo, LogoMark } from "@/components/Logo";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Button, buttonVariants } from "@/components/ui/button";
import { formatBytes } from "@/lib/format";
import { kindTone } from "@/lib/kind";
import type { FileKind } from "@/lib/types";
import { cn } from "@/lib/utils";

// ---- hero animation: three uploads, two identical, two blocks stored ----

const DROPS = [
  { name: "report.pdf", hash: "8f3a…c21e", delay: "0s" },
  { name: "logo.png", hash: "b70d…9a04", delay: "0.5s" },
  { name: "report-copy.pdf", hash: "8f3a…c21e", delay: "1s", duplicate: true },
];

function VaultAnimation() {
  return (
    <div className="vault-anim rounded-2xl border bg-card p-5 shadow-lift" aria-hidden="true">
      <p className="text-xs font-medium text-muted-foreground">Uploads</p>
      <ul className="mt-2 space-y-2">
        {DROPS.map((d) => (
          <li
            key={d.name}
            className="flex items-center justify-between gap-4 rounded-lg bg-muted px-3 py-2 text-sm"
            style={{ animation: `vault-drop 7s ${d.delay} infinite both` }}
          >
            <span className="truncate font-medium">{d.name}</span>
            <span className={cn("font-mono text-xs", d.duplicate ? "font-medium text-primary" : "text-muted-foreground")}>{d.hash}</span>
          </li>
        ))}
      </ul>

      <p className="mt-5 text-xs font-medium text-muted-foreground">Stored on disk</p>
      <div className="mt-2 flex gap-2">
        <div className="h-14 flex-1 rounded-lg bg-primary" style={{ animation: "vault-drop 7s 0.25s infinite both, vault-pulse 7s infinite" }} />
        <div className="h-14 flex-1 rounded-lg bg-primary/75" style={{ animation: "vault-drop 7s 0.75s infinite both" }} />
        {/* The duplicate's block appears, then slides onto the first and disappears. */}
        <div
          className="hatch-saved h-14 flex-1 rounded-lg"
          style={{ "--merge-x": "calc(-200% - 1rem)", animation: "vault-drop 7s 1.25s infinite both, vault-merge 7s infinite" } as CSSProperties}
        />
      </div>
      <p className="mt-4 text-sm text-muted-foreground" style={{ animation: "vault-count 7s infinite both" }}>
        3 files uploaded. <span className="font-semibold text-foreground">2 stored.</span>
      </p>
    </div>
  );
}

// ---- a still of the app, drawn with the app's own styles ----

const PREVIEW_FILES: { name: string; meta: string; kind: FileKind; art?: string; public?: boolean }[] = [
  { name: "hero-banner.png", meta: "184 KB · 2 hours ago", kind: "image", art: "linear-gradient(135deg, oklch(0.52 0.225 264), oklch(0.8 0.11 250))" },
  { name: "Q3-board-deck.pdf", meta: "3.2 MB · yesterday", kind: "document", public: true },
  { name: "team-offsite.png", meta: "212 KB · 3 days ago", kind: "image", art: "linear-gradient(160deg, oklch(0.6 0.16 30), oklch(0.86 0.1 75))" },
  { name: "design-assets.zip", meta: "9 MB · last week", kind: "archive" },
];

function AppPreview() {
  return (
    <div className="overflow-hidden rounded-2xl border bg-background shadow-2xl shadow-primary/15" aria-hidden="true">
      <div className="flex items-center gap-1.5 border-b bg-muted/60 px-4 py-2.5">
        <span className="size-2.5 rounded-full bg-foreground/15" />
        <span className="size-2.5 rounded-full bg-foreground/15" />
        <span className="size-2.5 rounded-full bg-foreground/15" />
        <span className="ml-3 rounded-md bg-background px-3 py-0.5 text-xs text-muted-foreground">bytesafe.vercel.app/files</span>
      </div>
      <div className="grid sm:grid-cols-[11rem_1fr]">
        <div className="hidden border-r bg-sidebar p-3 sm:block">
          <div className="flex items-center gap-2 px-1 text-sm font-semibold">
            <span className="grid size-6 place-items-center rounded-md bg-primary text-primary-foreground">
              <LogoMark className="size-4" />
            </span>
            ByteSafe
          </div>
          <ul className="mt-4 space-y-1 text-sm">
            {["Home", "My files", "Shared with me", "Public files"].map((item, i) => (
              <li key={item} className={cn("rounded-md px-2 py-1.5", i === 1 ? "bg-sidebar-accent font-medium" : "text-muted-foreground")}>
                {item}
              </li>
            ))}
          </ul>
          <div className="mt-8 px-1">
            <div className="flex h-2 overflow-hidden rounded-sm bg-muted">
              <div className="w-3/5 bg-primary" />
              <div className="hatch-saved flex-1" />
            </div>
            <p className="mt-1.5 text-xs text-muted-foreground">41 MB stored · 38% saved</p>
          </div>
        </div>
        <div className="p-4">
          <p className="text-base font-semibold tracking-tight">My files</p>
          <div className="mt-3 grid grid-cols-2 gap-3 lg:grid-cols-4">
            {PREVIEW_FILES.map((f) => (
              <div key={f.name} className="relative overflow-hidden rounded-xl border bg-card">
                <div
                  className="grid aspect-[4/3] place-items-center bg-[color-mix(in_srgb,var(--tone)_10%,var(--card))]"
                  style={f.art ? { background: f.art } : kindTone(f.kind)}
                >
                  {!f.art && <span className="tone-soft size-11 rounded-xl" />}
                </div>
                {f.public && (
                  <span className="absolute top-2 right-2 rounded-md bg-exposed-soft px-1.5 py-0.5 text-[0.65rem] font-medium text-exposed">Public</span>
                )}
                <div className="border-t px-2.5 py-2">
                  <p className="truncate text-xs font-medium">{f.name}</p>
                  <p className="truncate text-[0.65rem] text-muted-foreground">{f.meta}</p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

// ---- try it: fingerprint real files in the browser ----

interface Fingerprint {
  name: string;
  size: number;
  hash: string;
}

async function sha256(file: File): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", await file.arrayBuffer());
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function FingerprintDemo() {
  const [prints, setPrints] = useState<Fingerprint[]>([]);
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  async function add(files: FileList | null) {
    if (!files?.length) return;
    setBusy(true);
    try {
      const next: Fingerprint[] = [];
      for (const file of [...files].slice(0, 4)) {
        next.push({ name: file.name, size: file.size, hash: await sha256(file) });
      }
      setPrints((prev) => [...prev, ...next].slice(-4));
    } finally {
      setBusy(false);
    }
  }

  const unique = new Set(prints.map((p) => p.hash));
  const logical = prints.reduce((total, p) => total + p.size, 0);
  const physical = [...unique].reduce((total, hash) => total + (prints.find((p) => p.hash === hash)?.size ?? 0), 0);

  return (
    <div className="rounded-2xl border bg-card p-5 shadow-lift">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">Pick a file, then pick a copy of it. Nothing is uploaded.</p>
        <input
          ref={input}
          type="file"
          multiple
          className="sr-only"
          tabIndex={-1}
          aria-hidden="true"
          onChange={(e) => {
            void add(e.target.files);
            e.target.value = "";
          }}
        />
        <Button variant="outline" disabled={busy} onClick={() => input.current?.click()}>
          <FingerprintIcon />
          {busy ? "Reading…" : prints.length ? "Add another file" : "Choose a file"}
        </Button>
      </div>

      {prints.length === 0 ? (
        <p className="mt-4 rounded-xl border border-dashed px-4 py-10 text-center text-sm text-muted-foreground">
          Each file gets a fingerprint from its contents. Same contents, same fingerprint, stored once.
        </p>
      ) : (
        <>
          <ul className="mt-4 space-y-2" aria-live="polite">
            {prints.map((p, i) => {
              const duplicate = prints.findIndex((other) => other.hash === p.hash) < i;
              return (
                <li key={i} className={cn("rounded-xl border px-3 py-2", duplicate && "border-primary/40 bg-primary-soft")}>
                  <div className="flex items-baseline justify-between gap-3">
                    <p className="truncate text-sm font-medium">{p.name}</p>
                    <p className="tabular shrink-0 text-xs text-muted-foreground">{formatBytes(p.size)}</p>
                  </div>
                  <p className="truncate font-mono text-xs text-muted-foreground" title={p.hash}>
                    {p.hash}
                  </p>
                  <p className={cn("mt-1 text-xs", duplicate ? "font-medium text-primary" : "text-muted-foreground")}>
                    {duplicate ? "Same fingerprint as a file above. Stored once, no extra space." : "New contents. Stored."}
                  </p>
                </li>
              );
            })}
          </ul>
          <p className="mt-4 text-sm">
            {prints.length} {prints.length === 1 ? "file" : "files"}, {formatBytes(logical)} in total.{" "}
            <span className="font-medium">ByteSafe would keep {formatBytes(physical)} on disk.</span>
          </p>
        </>
      )}
    </div>
  );
}

const STEPS = [
  { title: "You upload a file", body: "It streams straight to disk while the server computes its SHA-256 fingerprint. Nothing is held in memory." },
  { title: "The fingerprint is looked up", body: "If those exact bytes are already stored, your file simply points at them. If not, they're kept under that fingerprint." },
  { title: "You decide who can open it", body: "Keep it private, share it with one person, or create a public link. Sharing never makes another copy." },
];

const FEATURES: { icon: LucideIcon; title: string; body: string }[] = [
  { icon: LayersIcon, title: "Stored once", body: "Ten uploads of the same file take the space of one. Your dashboard shows exactly how much that saves." },
  { icon: UsersIcon, title: "Share with a person", body: "Add someone by email and the file appears in their vault. Remove them and it's gone again." },
  { icon: GlobeIcon, title: "Public links", body: "One link anyone can open without an account, with a download count. Turn it off and it stops working at once." },
  { icon: KeyRoundIcon, title: "Sessions that expire", body: "Short-lived access tokens, rotating refresh tokens in an HttpOnly cookie, and sign-out everywhere on a password change." },
  { icon: ShieldCheckIcon, title: "Private by default", body: "Every request for a file is checked against its owner. Someone else's file looks exactly like one that doesn't exist." },
  { icon: GaugeIcon, title: "Admin overview", body: "Usage over time, storage by type, the largest accounts, and tools to remove accounts or take links down." },
];

export function LandingPage() {
  const { user } = useAuth();
  const demo = useDemoLogin();

  return (
    <div className="min-h-svh">
      {/* ---- hero: a flat tint of the brand colour, not a dark band ---- */}
      <div className="bg-primary-soft">
        <header className="mx-auto flex max-w-6xl items-center justify-between px-4 py-4 sm:px-6">
          <Logo className="text-lg" />
          <nav className="flex items-center gap-1" aria-label="Account">
            <ThemeToggle />
            {user ? (
              <Link to="/home" className={buttonVariants()}>
                Open my vault
              </Link>
            ) : (
              <>
                <Link to="/login" className={buttonVariants({ variant: "ghost" })}>
                  Sign in
                </Link>
                <Link to="/signup" className={buttonVariants()}>
                  Create account
                </Link>
              </>
            )}
          </nav>
        </header>

        <div className="mx-auto grid max-w-6xl items-center gap-10 px-4 pt-10 pb-40 sm:px-6 lg:grid-cols-[1.15fr_1fr] lg:pt-16 lg:pb-48">
          <div>
            <h1 className="text-5xl leading-[1.02] font-semibold text-balance sm:text-6xl lg:text-7xl">
              A file vault that never stores the same file twice.
            </h1>
            <p className="mt-6 max-w-xl text-lg text-muted-foreground">
              ByteSafe identifies every file by its contents. Identical files share one copy on disk, and you decide
              exactly who can open each one.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <Link to={user ? "/home" : "/signup"} className={buttonVariants({ size: "lg", className: "h-11 px-5 text-base" })}>
                {user ? "Open my vault" : "Create a free account"}
              </Link>
              {!user && demo.available && (
                <Button size="lg" variant="outline" className="h-11 bg-background px-5 text-base" disabled={demo.busy} onClick={demo.enter}>
                  {demo.busy ? "Opening the demo…" : "Look around the demo"}
                </Button>
              )}
            </div>
            {!user && demo.available && (
              <p className="mt-3 text-sm text-muted-foreground">The demo is a shared account filled with sample files. No sign-up needed.</p>
            )}
          </div>
          <VaultAnimation />
        </div>
      </div>

      <main>
        {/* The app preview sits across the edge of the hero. */}
        <div className="relative z-10 mx-auto -mt-28 max-w-5xl px-4 sm:px-6 lg:-mt-36">
          <AppPreview />
        </div>

        <section className="mx-auto max-w-6xl px-4 py-20 sm:px-6" aria-labelledby="how-heading">
          <h2 id="how-heading" className="max-w-2xl text-3xl font-semibold tracking-tight sm:text-4xl">
            What happens when you upload
          </h2>
          <ol className="mt-10 grid gap-8 md:grid-cols-3">
            {STEPS.map((step, i) => (
              <li key={step.title} className="border-t-2 border-primary pt-4">
                <p className="tabular text-sm font-semibold text-primary">Step {i + 1}</p>
                <h3 className="mt-1 text-xl font-semibold tracking-tight">{step.title}</h3>
                <p className="mt-2 leading-relaxed text-muted-foreground">{step.body}</p>
              </li>
            ))}
          </ol>
        </section>

        <section className="border-y bg-muted/40" aria-labelledby="try-heading">
          <div className="mx-auto grid max-w-6xl items-center gap-10 px-4 py-20 sm:px-6 lg:grid-cols-2">
            <div>
              <h2 id="try-heading" className="text-3xl font-semibold tracking-tight sm:text-4xl">
                See it with your own files
              </h2>
              <p className="mt-4 max-w-md leading-relaxed text-muted-foreground">
                This runs the same fingerprint the server uses, right here in your browser. Choose a file, then a copy
                of it under a different name, and watch the second one cost nothing.
              </p>
            </div>
            <FingerprintDemo />
          </div>
        </section>

        <section className="mx-auto max-w-6xl px-4 py-20 sm:px-6" aria-labelledby="features-heading">
          <h2 id="features-heading" className="max-w-2xl text-3xl font-semibold tracking-tight sm:text-4xl">
            Everything a small team needs from a shared drive
          </h2>
          <div className="mt-10 grid gap-x-10 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
            {FEATURES.map((f) => (
              <div key={f.title}>
                <span className="grid size-10 place-items-center rounded-xl bg-primary-soft text-primary" aria-hidden="true">
                  <f.icon className="size-5" />
                </span>
                <h3 className="mt-4 text-lg font-semibold tracking-tight">{f.title}</h3>
                <p className="mt-1.5 leading-relaxed text-muted-foreground">{f.body}</p>
              </div>
            ))}
          </div>
        </section>

        <section className="mx-auto max-w-6xl px-4 pb-20 sm:px-6">
          <div className="relative isolate overflow-hidden rounded-3xl bg-primary px-6 py-14 text-center text-primary-foreground sm:px-12">
            <div className="hatch-texture pointer-events-none absolute inset-0 -z-10" aria-hidden="true" />
            <h2 className="text-3xl font-semibold tracking-tight sm:text-4xl">Put your first file in the vault</h2>
            <p className="mx-auto mt-3 max-w-md text-primary-foreground/80">Free to use. Your files stay private until you share them.</p>
            <div className="mt-7 flex flex-wrap justify-center gap-3">
              {/* On the cobalt block the main button is white, so it stays the strongest thing there. */}
              <Link
                to={user ? "/home" : "/signup"}
                className={buttonVariants({ size: "lg", className: "h-11 bg-white px-5 text-base text-primary hover:bg-white/90" })}
              >
                {user ? "Open my vault" : "Create a free account"}
              </Link>
              {!user && demo.available && (
                <Button
                  size="lg"
                  variant="outline"
                  className="h-11 border-white/40 bg-transparent px-5 text-base text-primary-foreground hover:bg-white/10 hover:text-primary-foreground"
                  disabled={demo.busy}
                  onClick={demo.enter}
                >
                  Look around the demo
                </Button>
              )}
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2 px-4 py-6 text-sm text-muted-foreground sm:px-6">
          <p>Built by Punya Jain with Go, PostgreSQL and React.</p>
          <a href="https://github.com/punyajain312/ByteSafe" className="underline-offset-4 hover:text-foreground hover:underline">
            Source on GitHub
          </a>
        </div>
      </footer>
    </div>
  );
}
