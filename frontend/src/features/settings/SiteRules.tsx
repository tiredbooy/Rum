import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { loadSiteRules, saveSiteRules, type SiteRule } from "@/_lib/site-rules";

/** Per-host folder and night-queue choice, kept in this browser. */
export function SiteRules() {
  const [rules, setRules] = useState<SiteRule[]>(() => loadSiteRules());
  const [host, setHost] = useState("");
  const [folder, setFolder] = useState("");
  const [night, setNight] = useState(false);
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");

  const write = (next: SiteRule[]) => {
    setRules(next);
    saveSiteRules(next);
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-lg">Sites</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="grid gap-2 sm:grid-cols-2">
          <div className="space-y-1">
            <Label htmlFor="site-host">Host</Label>
            <Input id="site-host" value={host} onChange={(e) => setHost(e.target.value)} className="text-base" placeholder="cdn.example" />
          </div>
          <div className="space-y-1">
            <Label htmlFor="site-folder">Folder</Label>
            <Input id="site-folder" value={folder} onChange={(e) => setFolder(e.target.value)} className="text-base" />
          </div>
        </div>
        <div className="grid gap-2 sm:grid-cols-2">
          <div className="space-y-1">
            <Label htmlFor="site-user">User</Label>
            <Input id="site-user" value={user} onChange={(e) => setUser(e.target.value)} className="text-base" autoComplete="off" />
          </div>
          <div className="space-y-1">
            <Label htmlFor="site-pass">Password</Label>
            <Input id="site-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} className="text-base" autoComplete="off" />
          </div>
        </div>
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor="site-night">Night only</Label>
          <Switch id="site-night" checked={night} onCheckedChange={setNight} />
        </div>
        <Button
          type="button"
          className="min-h-11"
          disabled={!host.trim()}
          onClick={() => {
            const next = rules.filter((r) => r.host.toLowerCase() !== host.trim().toLowerCase());
            next.push({
              host: host.trim().toLowerCase(),
              folder: folder.trim(),
              night,
              user: user.trim(),
              password,
            });
            write(next);
            setHost("");
            setFolder("");
            setNight(false);
            setUser("");
            setPassword("");
          }}
        >
          Save site
        </Button>
        <ul className="space-y-1 text-sm">
          {rules.map((r) => (
            <li key={r.host} className="flex items-center justify-between gap-2">
              <span>{r.host}{r.night ? " · night" : ""}</span>
              <Button type="button" variant="ghost" className="min-h-11" onClick={() => write(rules.filter((x) => x.host !== r.host))}>
                Remove
              </Button>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
