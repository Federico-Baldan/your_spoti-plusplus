import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/client";
import { createLimiter, retryOnBusy } from "./story-load";

const deferred = () => {
  let done!: () => void;
  const promise = new Promise<void>((r) => (done = r));
  return { promise, done };
};
const tick = () => new Promise((r) => setTimeout(r, 0));

describe("createLimiter", () => {
  it("runs at most two at a time, in the order asked", async () => {
    const limit = createLimiter(2);
    const gates = [deferred(), deferred(), deferred()];
    const started: number[] = [];
    const all = gates.map((g, i) =>
      limit(async () => {
        started.push(i);
        await g.promise;
        return i;
      }),
    );
    await tick();
    expect(started).toEqual([0, 1]);
    gates[0]!.done();
    await tick();
    expect(started).toEqual([0, 1, 2]);
    gates[1]!.done();
    gates[2]!.done();
    await expect(Promise.all(all)).resolves.toEqual([0, 1, 2]);
  });

  it("does not start what was given up, and frees the slot after errors", async () => {
    const limit = createLimiter(1);
    const gone = new AbortController();
    gone.abort();
    const never = vi.fn(async () => 1);
    await expect(limit(never, gone.signal)).rejects.toThrow();
    expect(never).not.toHaveBeenCalled();
    await expect(
      limit(async () => Promise.reject(new Error("x"))),
    ).rejects.toThrow("x");
    await expect(limit(async () => 2)).resolves.toBe(2);
  });
});

describe("retryOnBusy", () => {
  const busy = new ApiError(429, "TOO_MANY_REQUESTS", "busy", 5);

  it("waits as long as the server says and asks once more", async () => {
    const sleep = vi.fn(async () => {});
    const fn = vi.fn().mockRejectedValueOnce(busy).mockResolvedValue("ok");
    await expect(retryOnBusy(fn, sleep)).resolves.toBe("ok");
    expect(sleep).toHaveBeenCalledWith(5000);
  });

  it("gives up after the second refusal", async () => {
    const fn = vi.fn().mockRejectedValue(busy);
    await expect(retryOnBusy(fn, async () => {})).rejects.toBe(busy);
    expect(fn).toHaveBeenCalledTimes(2);
  });

  it("does not repeat other failures", async () => {
    const tooLarge = new ApiError(422, "ANSWER_TOO_LARGE", "big");
    const fn = vi.fn().mockRejectedValue(tooLarge);
    await expect(retryOnBusy(fn, async () => {})).rejects.toBe(tooLarge);
    expect(fn).toHaveBeenCalledTimes(1);
  });
});
