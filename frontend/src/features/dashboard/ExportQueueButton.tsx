import { Button } from "@/components/ui/button";
import { rumGetCommand } from "@/_lib/export-queue";
import type { Download } from "@/_lib/types/download-types";
import { useDownloads } from "@/_lib/services/queries/download.queries";
import { toast } from "@/lib/toast";

/** Copies a rum get command for pending and paused jobs. */
export function ExportQueueButton() {
  const { data } = useDownloads("all");
  const copy = async () => {
    const urls = (data ?? [])
      .filter((d: Download) => d.status === "pending" || d.status === "paused")
      .map((d: Download) => d.url);
    const cmd = rumGetCommand(urls);
    if (!cmd) {
      toast.error("Nothing waiting");
      return;
    }
    try {
      await navigator.clipboard.writeText(cmd);
      toast.success("Queue copied");
    } catch {
      toast.error("Could not copy");
    }
  };
  return (
    <Button type="button" variant="outline" className="min-h-11" onClick={() => void copy()}>
      Copy queue
    </Button>
  );
}
