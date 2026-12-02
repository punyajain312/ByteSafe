import { LayoutGridIcon, ListIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { useViewMode } from "@/lib/viewMode";
import { cn } from "@/lib/utils";

/** Switches every file list between rows and tiles. */
export function ViewToggle({ className }: { className?: string }) {
  const [view, setView] = useViewMode();
  return (
    <div className={cn("flex rounded-lg border p-0.5", className)} role="group" aria-label="Layout">
      <Button variant={view === "list" ? "secondary" : "ghost"} size="icon-sm" aria-label="List view" aria-pressed={view === "list"} onClick={() => setView("list")}>
        <ListIcon />
      </Button>
      <Button variant={view === "grid" ? "secondary" : "ghost"} size="icon-sm" aria-label="Grid view" aria-pressed={view === "grid"} onClick={() => setView("grid")}>
        <LayoutGridIcon />
      </Button>
    </div>
  );
}
