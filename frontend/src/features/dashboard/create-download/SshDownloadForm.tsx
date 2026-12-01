import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { copyScp } from "@/_lib/services/api/scp-api";
import { toast } from "@/lib/toast";
import { useAddDialogStore } from "@/stores/add-dialog-store";

/** Copies one backup file with scp into the save folder. */
export function SshDownloadForm() {
  const setOpen = useAddDialogStore((s) => s.setOpen);
  const [user, setUser] = useState("");
  const [host, setHost] = useState("");
  const [path, setPath] = useState("");
  const [busy, setBusy] = useState(false);

  const copy = async () => {
    setBusy(true);
    try {
      const res = await copyScp({ user: user.trim(), host: host.trim(), path: path.trim() });
      toast.success(res.path);
      setOpen(false);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Copy failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="scp-user">User</Label>
          <Input id="scp-user" value={user} onChange={(e) => setUser(e.target.value)} className="text-base" autoComplete="off" />
        </div>
        <div className="space-y-2">
          <Label htmlFor="scp-host">Host</Label>
          <Input id="scp-host" value={host} onChange={(e) => setHost(e.target.value)} className="text-base" autoComplete="off" />
        </div>
      </div>
      <div className="space-y-2">
        <Label htmlFor="scp-path">Remote path</Label>
        <Input
          id="scp-path"
          value={path}
          onChange={(e) => setPath(e.target.value)}
          placeholder="/var/backups/db.sql"
          className="text-base"
          dir="ltr"
        />
      </div>
      <Button type="button" className="min-h-11" disabled={busy || !user || !host || !path} onClick={() => void copy()}>
        {busy ? "Copying…" : "Copy"}
      </Button>
    </div>
  );
}
