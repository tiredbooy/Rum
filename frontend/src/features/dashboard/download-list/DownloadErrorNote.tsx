import { Button } from "@/components/ui/button";
import { describeDownloadError } from "@/_lib/utils/download-errors";

interface DownloadErrorNoteProps {
  /** Backend error_code; missing for old jobs, which fall back to "unknown". */
  code?: string;
  /** Raw error text, kept for bug reports. */
  error: string;
  onRetry?: () => void;
}

/** One sentence and one Retry button on a failed row. */
export function DownloadErrorNote({ code, error, onRetry }: DownloadErrorNoteProps) {
  const { message } = describeDownloadError(code);

  return (
    <div className="flex flex-wrap items-center gap-2">
      <p className="text-sm text-destructive" title={error}>
        {message}
      </p>
      {onRetry && (
        <Button type="button" size="sm" variant="outline" className="min-h-11" onClick={onRetry}>
          Retry
        </Button>
      )}
    </div>
  );
}
