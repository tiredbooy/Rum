import { Button } from "@/components/ui/button";
import { describeDownloadError } from "@/_lib/utils/download-errors";

interface DownloadErrorNoteProps {
  /** Backend error_code; missing for old jobs, which fall back to "unknown". */
  code?: string;
  /** Raw error text, kept for bug reports. */
  error: string;
  onRetry?: () => void;
  /** Re-fetch only the bad part of a partial file. */
  onFix?: () => void;
}

/** One sentence and one action on a failed row. */
export function DownloadErrorNote({ code, error, onRetry, onFix }: DownloadErrorNoteProps) {
  const { message } = describeDownloadError(code);
  const raw = error.trim();
  const text = onFix
    ? "A segment failed."
    : !code || code === "unknown"
      ? raw || message
      : message;

  return (
    <div className="flex flex-wrap items-center gap-2">
      <p className="text-sm text-destructive" title={error}>
        {text}
      </p>
      {onFix ? (
        <Button type="button" size="sm" variant="outline" className="min-h-11" onClick={onFix}>
          Fix
        </Button>
      ) : (
        onRetry && (
          <Button type="button" size="sm" variant="outline" className="min-h-11" onClick={onRetry}>
            Retry
          </Button>
        )
      )}
    </div>
  );
}
