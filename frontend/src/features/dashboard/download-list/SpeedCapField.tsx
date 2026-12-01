import { useState } from "react";
import { Input } from "@/components/ui/input";
import { setJobSpeedLimit } from "@/_lib/services/api/download-api";
import { toast } from "@/lib/toast";

/** KB/s cap for one download. It applies the next time the download runs. */
export function SpeedCapField({ id, kbps }: { id: string; kbps?: number }) {
  const [value, setValue] = useState(kbps ? String(kbps) : "");
  const save = async () => {
    const n = value.trim() === "" ? 0 : Number(value);
    if (!Number.isFinite(n) || n < 0) {
      toast.error("Use 0 or more");
      return;
    }
    try {
      await setJobSpeedLimit(id, n);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not set the cap");
    }
  };
  return (
    <Input
      aria-label="Speed cap KB/s"
      inputMode="numeric"
      value={value}
      placeholder="No cap"
      title="KB/s for this download. Applies when it next runs."
      onChange={(e) => setValue(e.target.value)}
      onBlur={() => void save()}
      className="h-8 w-20 text-base"
    />
  );
}
