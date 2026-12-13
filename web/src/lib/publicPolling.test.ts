import { afterEach, expect, it, vi } from "vitest";
import { startPublicPolling } from "./publicPolling";

afterEach(() => vi.useRealTimers());

it("retries an initial failure and keeps the last successful refresh interval", async () => {
  vi.useFakeTimers();
  const poll = vi.fn<() => Promise<number | undefined>>()
    .mockResolvedValueOnce(undefined)
    .mockResolvedValueOnce(12)
    .mockResolvedValue(undefined);

  const stop = startPublicPolling(poll);
  await vi.advanceTimersByTimeAsync(29_999);
  expect(poll).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  expect(poll).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(24_000);
  expect(poll).toHaveBeenCalledTimes(4);
  stop();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(poll).toHaveBeenCalledTimes(4);
});

it("marks an in-flight request obsolete and stops polling when the view changes", async () => {
  vi.useFakeTimers();
  let finish!: () => void;
  const response = new Promise<void>((resolve) => { finish = resolve; });
  const commit = vi.fn();
  const poll = vi.fn(async (isCurrent: () => boolean) => {
    await response;
    if (isCurrent()) commit();
    return 10;
  });
  const stop = startPublicPolling(poll);
  stop();
  finish();
  await vi.advanceTimersByTimeAsync(60_000);
  expect(commit).not.toHaveBeenCalled();
  expect(poll).toHaveBeenCalledTimes(1);
});
