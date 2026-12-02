import { useRef, useState } from "react";
import { Link } from "react-router-dom";

import { useAuth } from "@/auth/context";
import { Logo } from "@/components/Logo";
import { ThemeToggle } from "@/components/ThemeToggle";
import { buttonVariants } from "@/components/ui/button";
import { formatBytes } from "@/lib/format";
import { cn } from "@/lib/utils";

interface Fingerprint {
  name: string;
  size: number;
  hash: string;
}

async function sha256(file: File): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", await file.arrayBuffer());
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

/**
 * The idea behind the product, made touchable: pick two files and see whether
 * ByteSafe would store them once or twice. Nothing leaves the browser.
 */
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
  const logical = prints.reduce((sum, p) => sum + p.size, 0);
  const physical = [...unique].reduce((sum, hash) => sum + (prints.find((p) => p.hash === hash)?.size ?? 0), 0);

  return (
    <div className="rounded-xl border bg-card p-5 shadow-sm">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="font-medium">Try it with your own files</h2>
          <p className="text-sm text-muted-foreground">Pick a file, then pick a copy of it. Nothing is uploaded.</p>
        </div>
        <input ref={input} type="file" multiple className="sr-only" tabIndex={-1} aria-hidden="true" onChange={(e) => { void add(e.target.files); e.target.value = ""; }} />
        <button type="button" className={buttonVariants({ variant: "outline" })} disabled={busy} onClick={() => input.current?.click()}>
          {busy ? "Reading…" : prints.length ? "Add another file" : "Choose a file"}
        </button>
      </div>

      {prints.length === 0 ? (
        <p className="mt-5 rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          Each file gets a fingerprint from its contents. Same contents, same fingerprint, stored once.
        </p>
      ) : (
        <>
          <ul className="mt-5 space-y-2" aria-live="polite">
            {prints.map((p, i) => {
              const duplicate = prints.findIndex((other) => other.hash === p.hash) < i;
              return (
                <li key={i} className={cn("rounded-lg border px-3 py-2", duplicate && "border-primary/40 bg-primary-soft")}>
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

const POINTS = [
  {
    title: "Stored once",
    body: "Upload the same file ten times, or have ten people upload it, and it takes the space of one. Your dashboard shows exactly how much that saves.",
  },
  {
    title: "Private unless you say otherwise",
    body: "Share a file with one person by email, or create a public link. Turn either off at any time and access ends immediately.",
  },
  {
    title: "Yours to take back",
    body: "Every download is the exact bytes you uploaded. Delete a file and its contents are removed as soon as nobody else holds a copy.",
  },
];

export function LandingPage() {
  const { user } = useAuth();
  return (
    <div className="min-h-svh">
      <header className="mx-auto flex max-w-6xl items-center justify-between px-4 py-4 sm:px-6">
        <Logo className="text-lg" />
        <nav className="flex items-center gap-1" aria-label="Account">
          <ThemeToggle />
          {user ? (
            <Link to="/files" className={buttonVariants()}>
              Open my files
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

      <main className="mx-auto max-w-6xl px-4 sm:px-6">
        <section className="grid items-center gap-10 py-12 lg:grid-cols-[1.05fr_1fr] lg:py-20">
          <div>
            <h1 className="text-4xl leading-[1.05] font-semibold tracking-tight text-balance sm:text-6xl">
              A file vault that never stores the same file twice.
            </h1>
            <p className="mt-5 max-w-xl text-lg text-muted-foreground">
              ByteSafe identifies every file by its contents. Identical files share one copy on disk, and you decide
              exactly who can open each one.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <Link to={user ? "/files" : "/signup"} className={buttonVariants({ size: "lg" })}>
                {user ? "Open my files" : "Create a free account"}
              </Link>
              {!user && (
                <Link to="/login" className={buttonVariants({ size: "lg", variant: "outline" })}>
                  Sign in
                </Link>
              )}
            </div>
          </div>
          <FingerprintDemo />
        </section>

        <section className="grid gap-8 border-t py-12 sm:grid-cols-3" aria-label="What ByteSafe does">
          {POINTS.map((point) => (
            <div key={point.title}>
              <h2 className="text-lg font-semibold tracking-tight">{point.title}</h2>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{point.body}</p>
            </div>
          ))}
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
