import { CheckIcon } from "lucide-react";
import { useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router-dom";

import { useAuth } from "@/auth/context";
import { useDemoLogin } from "@/auth/useDemoLogin";
import { Logo } from "@/components/Logo";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api";

const POINTS = [
  "Identical files are stored once, however many times they're uploaded",
  "Share with one person by email, or with anyone through a link",
  "Private by default, and access ends the moment you remove it",
];

function AuthLayout({ title, subtitle, children, footer }: { title: string; subtitle: string; children: ReactNode; footer: ReactNode }) {
  return (
    <div className="grid min-h-svh lg:grid-cols-[1fr_1.1fr]">
      {/* Brand panel: only on wide screens, where there is room for it. */}
      <aside className="relative isolate hidden flex-col justify-between overflow-hidden bg-primary p-10 text-primary-foreground lg:flex">
        <div className="hatch-texture pointer-events-none absolute inset-0 -z-10" aria-hidden="true" />
        <Link to="/" className="self-start rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
          <Logo className="text-lg" onBrand />
        </Link>
        <div>
          <p className="max-w-md text-4xl leading-[1.08] font-semibold tracking-[-0.03em] text-balance">
            A file vault that never stores the same file twice.
          </p>
          <ul className="mt-8 space-y-3 text-primary-foreground/85">
            {POINTS.map((point) => (
              <li key={point} className="flex gap-3">
                <CheckIcon className="mt-0.5 size-5 shrink-0" aria-hidden="true" />
                {point}
              </li>
            ))}
          </ul>
        </div>
        <div className="flex h-2.5 max-w-sm overflow-hidden rounded-sm bg-white/15" aria-hidden="true">
          <div className="w-3/5 bg-white" />
          <div className="flex-1 bg-[repeating-linear-gradient(-45deg,oklch(1_0_0/55%)_0_3px,transparent_3px_6px)]" />
        </div>
      </aside>

      <div className="flex flex-col">
        <header className="flex items-center justify-between px-4 py-3 sm:px-6">
          <Link to="/" className="rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none lg:invisible">
            <Logo />
          </Link>
          <ThemeToggle />
        </header>
        <main className="grid flex-1 place-items-center px-4 pb-16">
          <div className="w-full max-w-sm">
            <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
            <p className="mt-1.5 text-muted-foreground">{subtitle}</p>
            <div className="mt-7">{children}</div>
            <p className="mt-6 text-sm text-muted-foreground">{footer}</p>
          </div>
        </main>
      </div>
    </div>
  );
}

function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <p role="alert" className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {message}
    </p>
  );
}

/** Offers the shared sample account under the form, when there is one. */
function DemoOption() {
  const demo = useDemoLogin();
  if (!demo.available) return null;
  return (
    <>
      <div className="my-5 flex items-center gap-3 text-xs text-muted-foreground">
        <span className="h-px flex-1 bg-border" />
        or
        <span className="h-px flex-1 bg-border" />
      </div>
      <Button type="button" variant="outline" size="lg" className="h-10 w-full" disabled={demo.busy} onClick={demo.enter}>
        {demo.busy ? "Opening the demo…" : "Look around the demo account"}
      </Button>
      <p className="mt-2 text-center text-xs text-muted-foreground">A shared account filled with sample files.</p>
    </>
  );
}

export function LoginPage() {
  const { login } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(email, password); // the route guard redirects once signed in
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <AuthLayout
      title="Sign in"
      subtitle="Open your vault."
      footer={
        <>
          New here?{" "}
          <Link to="/signup" className="font-medium text-primary underline-offset-4 hover:underline">
            Create an account
          </Link>
        </>
      }
    >
      <form onSubmit={submit} className="grid gap-4">
        <FormError message={error} />
        <div className="grid gap-2">
          <Label htmlFor="email">Email</Label>
          <Input id="email" type="email" autoComplete="email" className="h-10" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="password">Password</Label>
          <Input id="password" type="password" autoComplete="current-password" className="h-10" value={password} onChange={(e) => setPassword(e.target.value)} required />
        </div>
        <Button type="submit" size="lg" className="h-10" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
        </Button>
      </form>
      <DemoOption />
    </AuthLayout>
  );
}

export function SignupPage() {
  const { signup } = useAuth();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await signup(name, email, password);
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <AuthLayout
      title="Create your account"
      subtitle="Free to use. Your files stay private until you share them."
      footer={
        <>
          Already have an account?{" "}
          <Link to="/login" className="font-medium text-primary underline-offset-4 hover:underline">
            Sign in
          </Link>
        </>
      }
    >
      <form onSubmit={submit} className="grid gap-4">
        <FormError message={error} />
        <div className="grid gap-2">
          <Label htmlFor="name">Name</Label>
          <Input id="name" autoComplete="name" className="h-10" value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required autoFocus />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="email">Email</Label>
          <Input id="email" type="email" autoComplete="email" className="h-10" value={email} onChange={(e) => setEmail(e.target.value)} required />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="password">Password</Label>
          <Input
            id="password"
            type="password"
            autoComplete="new-password"
            className="h-10"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            minLength={8}
            maxLength={72}
            aria-describedby="password-hint"
            required
          />
          <p id="password-hint" className="text-xs text-muted-foreground">
            At least 8 characters.
          </p>
        </div>
        <Button type="submit" size="lg" className="h-10" disabled={busy}>
          {busy ? "Creating account…" : "Create account"}
        </Button>
      </form>
      <DemoOption />
    </AuthLayout>
  );
}
