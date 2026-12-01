import { todayLabel, bytesFinishedToday } from "@/_lib/today-total";
import { useDownloads } from "@/_lib/services/queries/download.queries";

/** Gigabytes finished since local midnight. */
export function TodayTotal() {
  const { data } = useDownloads("completed");
  const text = todayLabel(bytesFinishedToday(data ?? []));
  return <p className="text-sm text-muted-foreground">{text}</p>;
}
