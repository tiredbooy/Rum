export function bytesFinishedToday(
  jobs: { status?: string; completed_at?: string; downloaded?: number; total_size?: number }[],
  now = new Date(),
): number {
  const start = new Date(now);
  start.setHours(0, 0, 0, 0);
  const from = start.getTime();
  return jobs.reduce((sum, job) => {
    if (job.status !== "completed" || !job.completed_at) return sum;
    const at = Date.parse(job.completed_at);
    if (!Number.isFinite(at) || at < from) return sum;
    return sum + (job.total_size || job.downloaded || 0);
  }, 0);
}

export function todayLabel(bytes: number): string {
  const gb = bytes / 1024 ** 3;
  if (gb >= 1) return `Today ${gb >= 10 ? Math.round(gb) : gb.toFixed(1)} GB`;
  return `Today ${Math.round(bytes / 1024 ** 2)} MB`;
}
