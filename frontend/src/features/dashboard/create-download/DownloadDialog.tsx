import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ResponsiveDialog } from "@/features/reusable/dialog/DialogShell";
import { DownloadTabs } from "./DownloadDialogTabs";
import { useDownloadRequestStore } from "@/stores/download-request-store";
import { useCreateDownloads } from "@/_lib/services/queries/download.queries";
import { useAddDialogStore } from "@/stores/add-dialog-store";
import { withCleanMirrors } from "@/_lib/mirrors";
import type { Download } from "@/_lib/types/download-types";
import { plannedPlace } from "@/_lib/planned-place";
import { useCategories } from "@/_lib/services/queries/categories.queries";
import { useSettings } from "@/_lib/services/queries/settings.queries";
import { useDownloads } from "@/_lib/services/queries/download.queries";
import { findDuplicate } from "@/_lib/duplicate-link";
import { openDownload } from "@/_lib/open-download";
import { useListView } from "@/features/dashboard/list-view/useListView";
import { loadSiteRules, ruleFor } from "@/_lib/site-rules";

export default function DownloadDialog() {
  const open = useAddDialogStore((s) => s.open);
  const setOpen = useAddDialogStore((s) => s.setOpen);
  const draft = useDownloadRequestStore((s) => s.draft);
  const updateDraft = useDownloadRequestStore((s) => s.updateDraft);
  const resetDraft = useDownloadRequestStore((s) => s.resetDraft);
  const saveDownloads = useCreateDownloads();
  const { data: categories } = useCategories();
  const { data: settings } = useSettings();
  const { data: existing } = useDownloads("all");
  const setQuery = useListView((s) => s.setQuery);
  const [review, setReview] = useState(false);
  // The Video tab has its own Download button.
  const currentTab = useAddDialogStore((s) => s.currentTab);
  const isVideo = currentTab === "video";
  const isSsh = currentTab === "ssh";

  const urls = (draft.urls ?? []).map((u) => u.trim()).filter(Boolean);
  const duplicate = findDuplicate(urls, existing ?? []);
  const place = plannedPlace({
    url: urls[0] ?? "",
    filename: draft.filename,
    destPath: draft.dest_path,
    outDir: settings?.out_dir,
    rules: categories?.rules,
    categoriesOn: categories?.enabled,
  });

  const close = () => {
    setReview(false);
    setOpen(false);
    resetDraft();
  };

  const openReview = () => {
    const rule = ruleFor(urls[0] ?? "", loadSiteRules());
    if (rule) {
      updateDraft({
        dest_path: draft.dest_path?.trim() ? draft.dest_path : rule.folder || draft.dest_path,
        night_queue: rule.night || draft.night_queue,
        auth_user: rule.user || undefined,
        auth_pass: rule.password || undefined,
      });
    }
    setReview(true);
  };

  const start = () => {
    if (urls.length) void saveDownloads.mutateAsync(withCleanMirrors(draft));
    close();
  };

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) close();
        else setOpen(true);
      }}
      title={review ? "Start download" : "Add Downloads"}
      size="2xl"
      description={review ? "Check the name and folder." : "Choose a method to add downloads."}
      footer={
        <div className="flex w-full justify-end gap-2">
          {review ? (
            <>
              <Button variant="outline" onClick={() => setReview(false)}>
                Back
              </Button>
              <Button onClick={start} disabled={!urls.length || saveDownloads.isPending}>
                {duplicate ? "Download anyway" : "Start"}
              </Button>
            </>
          ) : (
            <>
              <Button variant="outline" onClick={close}>
                Cancel
              </Button>
              {!isVideo && !isSsh && (
                <Button onClick={() => urls.length && openReview()} disabled={!urls.length}>
                  Review
                </Button>
              )}
            </>
          )}
        </div>
      }
    >
      {review ? (
        <div className="space-y-4">
          <p className="text-sm font-medium">{place.name}</p>
          {urls.length > 1 && (
            <p className="text-sm text-muted-foreground">{urls.length} links</p>
          )}
          <p className="text-sm text-muted-foreground">Size when the server answers</p>
          {((existing ?? []) as Download[]).some(
            (j) => j.status === "completed" && j.filename && j.filename === place.name,
          ) && <p className="text-sm">A finished file has this name.</p>}
          {duplicate && (
            <div className="flex flex-wrap items-center gap-2">
              <p className="text-sm">Already in your list.</p>
              <Button
                type="button"
                variant="outline"
                className="min-h-11"
                onClick={() => {
                  if (duplicate.status === "completed") void openDownload(duplicate.id);
                  setQuery(duplicate.filename || duplicate.url);
                  close();
                }}
              >
                {duplicate.status === "completed" ? "Open file" : "Show"}
              </Button>
            </div>
          )}
          <div className="space-y-2">
            <Label htmlFor="review-folder">Folder</Label>
            <Input
              id="review-folder"
              value={draft.dest_path ?? ""}
              placeholder={place.folder}
              onChange={(e) => updateDraft({ dest_path: e.target.value })}
              className="text-base"
            />
          </div>
        </div>
      ) : (
        <DownloadTabs />
      )}
    </ResponsiveDialog>
  );
}
