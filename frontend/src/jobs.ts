export interface JobAccepted {
  job_id: string;
  status?: string;
}

export function isJobAccepted(value: unknown): value is JobAccepted {
  return Boolean(
    value &&
      typeof value === 'object' &&
      typeof (value as { job_id?: unknown }).job_id === 'string'
  );
}

export function withAsync(url: string): string {
  return `${url}${url.includes('?') ? '&' : '?'}async=true`;
}

/**
 * Polls a background deployment job until it completes. Long operations run in
 * the Guard process so a reverse-proxy timeout (NPM 504, Cloudflare 524) can no
 * longer interrupt them.
 */
export async function waitForJob<T>(
  jobId: string,
  options?: { intervalMs?: number; timeoutMs?: number }
): Promise<T> {
  const intervalMs = options?.intervalMs ?? 1500;
  const timeoutMs = options?.timeoutMs ?? 20 * 60 * 1000;
  const started = Date.now();

  for (;;) {
    const res = await fetch(`/api/jobs/${encodeURIComponent(jobId)}`, {
      cache: 'no-store',
    });
    if (!res.ok) {
      throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
    }
    const data = (await res.json()) as {
      status?: string;
      result?: T;
      error?: string;
    };
    if (data.status === 'done') {
      return data.result as T;
    }
    if (data.status === 'error') {
      throw new Error(data.error || 'job failed');
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('job timed out');
    }
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}
