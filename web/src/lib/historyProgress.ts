import type { Job } from "./vault";

// The first snapshot may contain old results. Later transitions are determined
// by job ID, not by comparing the browser's clock with the server's clock.
export function trackProgress() {
  let stamp: string | undefined;
  const finished = new Map<string, string>();
  const manual = new Map<string, string>();
  return {
    started(job: Job) {
      manual.set(job.account, job.id);
    },
    observe(jobs: Job[]) {
      const next = JSON.stringify(jobs.map((j) => [j.id, j.state, j.kind, Math.floor(j.page / 10)]));
      const completed: Job[] = [];
      for (const job of jobs) {
        if (job.state === "running" || finished.get(job.account) === job.id) continue;
        const own = manual.get(job.account) === job.id;
        if (own || stamp !== undefined) completed.push(job);
        if (own) manual.delete(job.account);
        finished.set(job.account, job.id);
      }
      const changed = completed.length > 0 || (stamp !== undefined && stamp !== next);
      stamp = next;
      return { changed, completed };
    },
  };
}

export function watchHistory(
  reload: () => void,
  poll: (current: () => boolean, reloading: boolean) => Promise<number>,
) {
  let timer: number | undefined;
  let generation = 0;
  const stop = () => {
    generation++;
    window.clearTimeout(timer);
  };
  const progress = (reloading = false) => {
    stop();
    if (document.hidden) return;
    const id = generation;
    const current = () => id === generation && !document.hidden;
    void poll(current, reloading).then((delay) => {
      if (current()) timer = window.setTimeout(refresh, delay);
    });
  };
  const local = () => {
    if (!document.hidden) reload();
  };
  const refresh = () => progress();
  const resume = () => {
    local();
    progress(true);
  };
  document.addEventListener("visibilitychange", resume);
  window.addEventListener("history-local", local);
  window.addEventListener("history-progress", refresh);
  resume();
  return () => {
    stop();
    document.removeEventListener("visibilitychange", resume);
    window.removeEventListener("history-local", local);
    window.removeEventListener("history-progress", refresh);
  };
}
