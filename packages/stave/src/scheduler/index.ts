// INV-06: Cancellable Scheduler owned by Stave ObjectGraph, replacing raw setTimeout/setInterval in UI.

export interface ScheduledHandle {
  cancel(): void;
}

export class StaveScheduler {
  private readonly timers = new Set<ReturnType<typeof globalThis.setTimeout>>();

  schedule(delayMs: number, fn: () => void): ScheduledHandle {
    const id = globalThis.setTimeout(() => {
      this.timers.delete(id);
      fn();
    }, delayMs);
    this.timers.add(id);
    return {
      cancel: () => {
        if (this.timers.has(id)) {
          globalThis.clearTimeout(id);
          this.timers.delete(id);
        }
      },
    };
  }

  disposeAll(): void {
    for (const id of this.timers) {
      globalThis.clearTimeout(id);
    }
    this.timers.clear();
  }
}
