import assert from "node:assert/strict";
import { _resetBgTimerForTest, bgClearTimer, bgSetInterval, bgSetTimeout, bgWorkerActive } from "../src/bgtimer.ts";

// 1. Node 环境无 Worker：自动退回原生定时器，支持 setTimeout / setInterval / clearTimer
{
  _resetBgTimerForTest();
  assert.equal(bgWorkerActive(), false, "Node 环境无 Worker 时退回原生定时器");

  let fired = 0;
  await new Promise<void>((resolve) => {
    const t = bgSetTimeout(() => { fired++; resolve(); }, 15);
    assert.equal(t.kind, "native");
  });
  assert.equal(fired, 1, "native bgSetTimeout 正常触发");

  let cancelled = 0;
  const tc = bgSetTimeout(() => { cancelled++; }, 15);
  bgClearTimer(tc);
  await new Promise((r) => setTimeout(r, 40));
  assert.equal(cancelled, 0, "native bgClearTimer 取消 timeout 后不再触发");

  let ticks = 0;
  const ti = bgSetInterval(() => { ticks++; }, 12);
  assert.equal(ti.kind, "native");
  await new Promise((r) => setTimeout(r, 45));
  bgClearTimer(ti);
  const after = ticks;
  await new Promise((r) => setTimeout(r, 35));
  assert.ok(after >= 2, `native bgSetInterval 多次触发（actual=${after}）`);
  assert.equal(ticks, after, "native bgClearTimer 停止 interval 后不再递增");
}

// 2. 模拟浏览器 Worker 环境：所有定时器共用同一个 Worker，锁屏/后台不受主线程限速
{
  _resetBgTimerForTest();
  const posted: Array<{ c: number; id: number; ms?: number }> = [];
  let createdWorkers = 0;
  let lastWorker: { onmessage: ((ev: { data: number }) => void) | null; postMessage: (m: { c: number; id: number; ms?: number }) => void; terminate: () => void } | null = null;
  const origWorker = (globalThis as Record<string, unknown>).Worker;
  const origCreate = URL.createObjectURL;
  const origRevoke = URL.revokeObjectURL;

  (globalThis as Record<string, unknown>).Worker = class FakeWorker {
    onmessage: ((ev: { data: number }) => void) | null = null;
    constructor(_url: string) {
      createdWorkers++;
      lastWorker = this;
    }
    postMessage(m: { c: number; id: number; ms?: number }) {
      posted.push(m);
    }
    terminate() {}
  };
  URL.createObjectURL = () => "blob:fake-bgtimer";
  URL.revokeObjectURL = () => {};

  try {
    assert.equal(bgWorkerActive(), true, "浏览器环境启用 Worker 定时器");
    assert.equal(createdWorkers, 1, "全局只创建 1 个共用 Worker");

    let ivCount = 0;
    const iv = bgSetInterval(() => { ivCount++; }, 120);
    assert.equal(iv.kind, "worker");

    let toCount = 0;
    const to = bgSetTimeout(() => { toCount++; }, 480);
    assert.equal(to.kind, "worker");

    assert.equal(createdWorkers, 1, "多个定时器复用同一个 Worker");
    assert.deepEqual(posted, [
      { c: 1, id: 1, ms: 120 },
      { c: 2, id: 2, ms: 480 },
    ]);

    // 模拟 Worker 回传 tick：interval 多次触发，timeout 触发一次后自动删除
    lastWorker!.onmessage!({ data: 1 });
    lastWorker!.onmessage!({ data: 1 });
    lastWorker!.onmessage!({ data: 2 });
    lastWorker!.onmessage!({ data: 2 }); // 重复回传不应二次触发
    assert.equal(ivCount, 2, "worker interval 正常重复触发");
    assert.equal(toCount, 1, "worker timeout 只触发一次");

    // 取消 interval 后即使收到滞留消息也不再触发
    bgClearTimer(iv);
    assert.deepEqual(posted[posted.length - 1], { c: 3, id: 1 });
    lastWorker!.onmessage!({ data: 1 });
    assert.equal(ivCount, 2, "worker clearTimer 后忽略滞留消息");

    // 单个回调抛错不影响其他定时器
    const origErr = console.error;
    console.error = () => {};
    try {
      const bad = bgSetInterval(() => { throw new Error("boom"); }, 50);
      let ok = 0;
      const good = bgSetInterval(() => { ok++; }, 50);
      lastWorker!.onmessage!({ data: bad.kind === "worker" ? bad.id : -1 });
      lastWorker!.onmessage!({ data: good.kind === "worker" ? good.id : -1 });
      assert.equal(ok, 1, "一个定时器回调抛错不会打断同 Worker 上的其他定时器");
      bgClearTimer(bad);
      bgClearTimer(good);
    } finally {
      console.error = origErr;
    }
  } finally {
    _resetBgTimerForTest();
    (globalThis as Record<string, unknown>).Worker = origWorker;
    URL.createObjectURL = origCreate;
    URL.revokeObjectURL = origRevoke;
  }
}

console.log("PASS bgtimer.test.ts (后台 Worker 防限速定时器：原生退回、单 Worker 共用、取消与异常隔离)");
