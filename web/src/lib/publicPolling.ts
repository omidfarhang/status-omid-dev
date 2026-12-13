export function startPublicPolling(
  refresh: (isCurrent: () => boolean) => Promise<number | undefined>,
  retry = true,
) {
  let current = true;
  let timer: ReturnType<typeof setTimeout>;
  let delay = 30;

  async function poll() {
    const nextDelay = await refresh(() => current);
    if (current && retry) {
      delay = Math.max(10, nextDelay ?? delay);
      timer = setTimeout(() => void poll(), delay * 1000);
    }
  }
  void poll();
  return () => {
    current = false;
    clearTimeout(timer);
  };
}
