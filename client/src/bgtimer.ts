// 后台防限速定时器：把脚本、挂机轮询、战后连补、心跳与画面保活统一挂到同一个 Dedicated Web Worker 上。
// 浏览器在锁屏、窗口被完全遮挡或切到后台超过 5 分钟后会启用 Intensive Wake Up Throttling，
// 把主线程的 setInterval / setTimeout 强制限速到 60 秒一次；Dedicated Worker 里的定时器不受该限速影响。
// 在没有 Worker 的环境（如 Node 单元测试）自动退回原生 setInterval / setTimeout。

export type BgTimer = { readonly kind: "worker"; readonly id: number } | { readonly kind: "native"; readonly repeat: boolean; readonly handle: ReturnType<typeof setInterval> };

interface Entry {
  fn: () => void;
  repeat: boolean;
}

const WORKER_SRC = `
const m = new Map();
self.onmessage = (e) => {
  const d = e.data;
  if (d.c === 1) {
    m.set(d.id, setInterval(() => postMessage(d.id), d.ms));
  } else if (d.c === 2) {
    m.set(d.id, setTimeout(() => { m.delete(d.id); postMessage(d.id); }, d.ms));
  } else if (d.c === 3) {
    const h = m.get(d.id);
    if (h !== undefined) { clearInterval(h); clearTimeout(h); m.delete(d.id); }
  }
};
`;

let worker: Worker | null = null;
let workerTried = false;
let nextId = 1;
const entries = new Map<number, Entry>();

function ensureWorker(): Worker | null {
  if (workerTried) return worker;
  workerTried = true;
  if (typeof Worker !== "function" || typeof Blob !== "function" || typeof URL === "undefined" || typeof URL.createObjectURL !== "function") {
    return null;
  }
  try {
    const url = URL.createObjectURL(new Blob([WORKER_SRC], { type: "text/javascript" }));
    const w = new Worker(url);
    URL.revokeObjectURL(url);
    w.onmessage = (ev: MessageEvent) => {
      const id = ev.data as number;
      const entry = entries.get(id);
      if (!entry) return;
      if (!entry.repeat) entries.delete(id);
      try {
        entry.fn();
      } catch (err) {
        console.error(err);
      }
    };
    worker = w;
  } catch {
    worker = null;
  }
  return worker;
}

/** 当前是否成功启用了后台 Web Worker 节拍器 */
export function bgWorkerActive(): boolean {
  return ensureWorker() !== null;
}

/** 不会在锁屏/切后台时被限速到 60 秒的周期定时器 */
export function bgSetInterval(fn: () => void, ms: number): BgTimer {
  const w = ensureWorker();
  if (w) {
    const id = nextId++;
    entries.set(id, { fn, repeat: true });
    w.postMessage({ c: 1, id, ms });
    return { kind: "worker", id };
  }
  return { kind: "native", repeat: true, handle: setInterval(fn, ms) };
}

/** 不会在锁屏/切后台时被限速到 60 秒的单次定时器 */
export function bgSetTimeout(fn: () => void, ms: number): BgTimer {
  const w = ensureWorker();
  if (w) {
    const id = nextId++;
    entries.set(id, { fn, repeat: false });
    w.postMessage({ c: 2, id, ms });
    return { kind: "worker", id };
  }
  return { kind: "native", repeat: false, handle: setTimeout(fn, ms) };
}

/** 取消由 bgSetInterval 或 bgSetTimeout 创建的定时器 */
export function bgClearTimer(t: BgTimer | null | undefined): void {
  if (!t) return;
  if (t.kind === "worker") {
    entries.delete(t.id);
    worker?.postMessage({ c: 3, id: t.id });
    return;
  }
  if (t.repeat) clearInterval(t.handle);
  else clearTimeout(t.handle);
}

/** 仅用于单元测试重置模块状态 */
export function _resetBgTimerForTest(): void {
  worker?.terminate?.();
  worker = null;
  workerTried = false;
  nextId = 1;
  entries.clear();
}
