/**
 * Runs at most `running` jobs at once and keeps at most `waiting` more; a job
 * past that is refused, so a page that asks without end holds up only itself.
 */
export function limiter(running: number, waiting: number) {
  let active = 0;
  const queue: (() => void)[] = [];
  const next = () => {
    active--;
    queue.shift()?.();
  };
  return async function run<T>(job: () => Promise<T>): Promise<T> {
    if (active >= running) {
      if (queue.length >= waiting) {
        throw new Error("The page asks for too much at once");
      }
      await new Promise<void>((resolve) => queue.push(resolve));
    }
    active++;
    try {
      return await job();
    } finally {
      next();
    }
  };
}
