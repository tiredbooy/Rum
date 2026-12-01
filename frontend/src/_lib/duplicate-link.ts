export interface ExistingJob {
  id: string;
  url: string;
  status: string;
  filename?: string;
}

/** The first job whose URL matches one being added. */
export function findDuplicate(urls: string[], jobs: ExistingJob[]): ExistingJob | undefined {
  const want = new Set(urls.map((u) => u.trim()).filter(Boolean));
  return jobs.find((j) => want.has(j.url.trim()));
}
