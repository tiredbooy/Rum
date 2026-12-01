import { isNightWaiting, tonightLine } from "@/_lib/night-plan";
import { useDownloads } from "@/_lib/services/queries/download.queries";
import { useNightPlan } from "@/_lib/services/queries/night-plan.queries";
import { useListView } from "./list-view/useListView";
import { cn } from "@/lib/utils";

/**
 * Match. One line above the list when the night plan is on.
 * Type: existing body. Color: muted text, primary when the list is filtered.
 * Space: the toolbar gap. Signature: the numbers, not a sentence.
 * Reflow: wraps on a narrow pane. Hidden when the plan is off.
 */
export function TonightLine() {
  const { data: plan } = useNightPlan();
  const { data: downloads } = useDownloads("all");
  const night = useListView((s) => s.night);
  const setNight = useListView((s) => s.setNight);
  const setTab = useListView((s) => s.setTab);

  if (!plan) return null;
  const waiting = (downloads ?? []).filter(isNightWaiting).length;
  const text = tonightLine(plan, waiting);
  if (!text) return null;

  return (
    <button
      type="button"
      aria-pressed={!!night}
      onClick={() => {
        if (night) {
          setNight(false);
          return;
        }
        setTab("all");
        setNight(true);
      }}
      className={cn(
        "min-h-11 w-full rounded-md px-3 text-start text-sm text-muted-foreground",
        "hover:bg-muted/60 active:scale-[0.99] [-webkit-tap-highlight-color:transparent]",
        night && "bg-primary/10 text-foreground",
      )}
    >
      {text}
    </button>
  );
}
