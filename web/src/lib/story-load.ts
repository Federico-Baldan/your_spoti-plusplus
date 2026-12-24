// The story asks for about a dozen statistics; the server answers six of an
// account at a time (three of a share link), so they queue here.
import { ApiError } from "@/api/client";

/** Runs at most max tasks at a time, in the order they were given. */
export function createLimiter(max: number) {
  let running = 0;
  const waiting: (() => void)[] = [];
  const next = () => {
    if (running < max) waiting.shift()?.();
  };
  return <T>(task: () => Promise<T>, signal?: AbortSignal): Promise<T> =>
    new Promise<T>((resolve, reject) => {
      waiting.push(() => {
        // Given up while it waited (the story was closed): do not ask.
        if (signal?.aborted) {
          reject(new DOMException("aborted", "AbortError"));
          next();
          return;
        }
        running += 1;
        task()
          .then(resolve, reject)
          .finally(() => {
            running -= 1;
            next();
          });
      });
      next();
    });
}

const wait = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** On 429 waits for Retry-After and asks once more; nothing else is retried. */
export async function retryOnBusy<T>(
  fn: () => Promise<T>,
  sleep: (ms: number) => Promise<void> = wait,
): Promise<T> {
  try {
    return await fn();
  } catch (err) {
    if (!(err instanceof ApiError) || err.status !== 429) throw err;
    await sleep((err.retryAfter ?? 5) * 1000);
    return fn();
  }
}
