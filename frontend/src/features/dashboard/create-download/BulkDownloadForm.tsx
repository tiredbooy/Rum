import { useState, useEffect } from "react";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Clipboard, CheckSquare, Square } from "lucide-react";
import { isValidUrl } from "@/_lib/utils/validators";
import { useClipboardUrl } from "@/hooks/useClipBoardUrl";
import { useDownloadRequestStore } from "@/stores/download-request-store";
import { NightToggle } from "./NightToggle";

interface ParsedLine {
  index: number;
  text: string;
  url: string | null;
  selected: boolean;
}

export function BulkDownloadForm() {
  const draft = useDownloadRequestStore((s) => s.draft);
  const updateDraft = useDownloadRequestStore((s) => s.updateDraft);

  const outputFolder = draft.dest_path ?? "";

  const [rawText, setRawText] = useState("");
  const [lines, setLines] = useState<ParsedLine[]>([]);
  const { readRawText } = useClipboardUrl();

  useEffect(() => {
    const textLines = rawText.split("\n");
    const newLines: ParsedLine[] = textLines.map((line, index) => {
      const trimmed = line.trim();
      const url = isValidUrl(trimmed) ? trimmed : null;
      return {
        index,
        text: trimmed,
        url,
        selected: url ? true : false,
      };
    });
    setLines(newLines);
  }, [rawText]);

  useEffect(() => {
    const selectedUrls = lines
      .filter((l) => l.selected && l.url)
      .map((l) => l.url!);
    updateDraft({ urls: selectedUrls, dest_path: outputFolder });
  }, [lines, outputFolder, updateDraft]);

  // Statistics
  const totalUrls = lines.filter((l) => l.url).length;
  const selectedCount = lines.filter((l) => l.selected).length;

  const toggleLine = (index: number) => {
    setLines((prev) =>
      prev.map((line) =>
        line.index === index ? { ...line, selected: !line.selected } : line,
      ),
    );
  };

  const selectAll = () => {
    setLines((prev) => prev.map((line) => ({ ...line, selected: true })));
  };

  const deselectAll = () => {
    setLines((prev) => prev.map((line) => ({ ...line, selected: false })));
  };

  const handlePaste = async () => {
    const text = await readRawText();
    if (text) setRawText(text);
  };

  useEffect(() => {
    if (rawText === "") {
      readRawText().then((text) => {
        if (text && text.trim()) setRawText(text);
      });
    }
  }, []);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <Label htmlFor="bulk-urls">Links</Label>
        <Button type="button" variant="outline" className="min-h-11" onClick={handlePaste}>
          <Clipboard className="h-4 w-4" />
          Paste
        </Button>
      </div>
      <Textarea
        id="bulk-urls"
        placeholder={"https://example.com/file1.zip\nhttps://example.com/file2.mp4"}
        value={rawText}
        onChange={(e) => setRawText(e.target.value)}
        className="min-h-28 resize-y break-all text-base"
        rows={5}
      />
      <p className="text-sm text-muted-foreground">{selectedCount} selected</p>
      {rawText.trim() !== "" && totalUrls === 0 && (
        <p className="text-sm text-destructive">No valid links. One per line.</p>
      )}
      {totalUrls > 0 && (
        <div className="space-y-2">
          <div className="flex gap-2">
            <Button variant="ghost" className="min-h-11" onClick={selectAll}>
              <CheckSquare className="h-4 w-4" /> All
            </Button>
            <Button variant="ghost" className="min-h-11" onClick={deselectAll}>
              <Square className="h-4 w-4" /> None
            </Button>
          </div>
          <div className="max-h-64 overflow-y-auto overscroll-contain rounded-md border border-border">
            {lines
              .filter((line) => line.url)
              .map((line) => (
                <label
                  key={line.index}
                  className="flex min-h-11 items-center gap-3 border-b border-border px-3 last:border-b-0"
                >
                  <Checkbox
                    checked={line.selected}
                    onCheckedChange={() => toggleLine(line.index)}
                  />
                  <span className="min-w-0 truncate text-sm" dir="ltr">
                    {line.url}
                  </span>
                </label>
              ))}
          </div>
        </div>
      )}
      <div className="space-y-2">
        <Label htmlFor="bulk-output">Folder</Label>
        <Input
          id="bulk-output"
          placeholder="downloads/videos"
          value={outputFolder}
          onChange={(e) => updateDraft({ dest_path: e.target.value })}
          className="text-base"
        />
      </div>
      <NightToggle id="bulk-night" />
    </div>
  );
}
