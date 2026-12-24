import { describe, expect, it } from "vitest";
import { limiter } from "./limiter";

describe("limiter", () => {
  it("runs so many at once, queues so many more and refuses the rest", async () => {
    const run = limiter(2, 1);
    const finish: (() => void)[] = [];
    const started: number[] = [];
    const job = (n: number) =>
      run(async () => {
        started.push(n);
        await new Promise<void>((resolve) => finish.push(resolve));
        return n;
      });
    const jobs = [job(1), job(2), job(3)];
    await expect(job(4)).rejects.toThrow("too much at once");
    expect(started).toEqual([1, 2]);
    finish[0]();
    await jobs[0];
    await new Promise((resolve) => setTimeout(resolve));
    expect(started).toEqual([1, 2, 3]);
    finish[1]();
    finish[2]();
    await expect(Promise.all(jobs)).resolves.toEqual([1, 2, 3]);
  });

  it("goes on after a job that failed", async () => {
    const run = limiter(1, 0);
    await expect(run(() => Promise.reject(new Error("no")))).rejects.toThrow(
      "no"
    );
    await expect(run(async () => "yes")).resolves.toBe("yes");
  });
});
