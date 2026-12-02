import { Link } from "react-router-dom";

import { Logo } from "@/components/Logo";
import { buttonVariants } from "@/components/ui/button";

export function NotFoundPage() {
  return (
    <main className="grid min-h-svh place-items-center px-4">
      <div className="max-w-sm">
        <Logo />
        <h1 className="mt-6 text-2xl font-semibold tracking-tight">This page doesn't exist</h1>
        <p className="mt-2 text-sm text-muted-foreground">The address may be mistyped, or the page may have moved.</p>
        <Link to="/files" className={buttonVariants({ className: "mt-5" })}>
          Go to my files
        </Link>
      </div>
    </main>
  );
}
