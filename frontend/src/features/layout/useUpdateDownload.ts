import { ApiError } from "@/_lib/services/api/api";
import { useDownloadUpdate } from "@/_lib/services/queries/update.queries";
import type { UpdateStatus } from "@/_lib/update-notice";
import { describeDownloadError } from "@/_lib/utils/download-errors";
import { openInBrowser, quitApp } from "@/_lib/wails";
import { toast } from "@/lib/toast";

/** Opens the release page: system browser in the desktop shell, a tab otherwise. */
export function openReleasePage(url?: string) {
  if (!url) return;
  if (!openInBrowser(url)) window.open(url, "_blank", "noopener,noreferrer");
}

/**
 * Downloads the installer, verifies it, starts it, then quits Rum when the
 * installer needs this process gone. Failures open the release page.
 */
export function useUpdateDownload(status: UpdateStatus | undefined) {
  const mutation = useDownloadUpdate();

  const start = () =>
    mutation.mutate(undefined, {
      onSuccess: (res) => {
        if (res.restart) {
          toast.success("Installing update");
          quitApp();
          return;
        }
        if (res.applied) {
          toast.success("Installer opened");
          return;
        }
        toast.success("Update saved. Open it from your downloads.");
      },
      onError: (err) => {
        const code = err instanceof ApiError ? err.code : undefined;
        const { message, action } = describeDownloadError(
          code === "update_verify_failed" || code === "update_check_failed" ? code : "update_check_failed",
        );
        toast.error(`${message} ${action}`);
        openReleasePage(status?.release_url);
      },
    });

  return { start, busy: mutation.isPending };
}
