// 宠物窗口状态钮循环（pets.ts nextPetStep / PetWindow.cycle）的回归测试。运行：node client/test/pets.test.ts
// 循环：休息 → 待命 → 出战 → 骑乘 → 休息；只有 rideInfo === "ok" 的宠物有骑乘这一档。
(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
(globalThis as any).document ??= { createElement: () => ({ getContext: () => ({ font: "", measureText: (s: string) => ({ width: s.length * 7 }) }) }) }; // ui.measure 要用
const { nextPetStep, PetWindow } = await import("../src/pets.ts");

let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };
const P = (slot: number, state: string, o: Record<string, unknown> = {}): any => ({ slot, state, name: `宠${slot}`, freeName: "", level: 1, trans: 0, attrs: [], loyalty: 100, hp: 50, maxHp: 50, rideInfo: "no", rideable: false, ...o });
const C = (o: Record<string, unknown> = {}) => ({ hasBattle: false, selected: 0, riding: -1, rideBlocked: -1, ...o }) as any;
const eq = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const S = (state: string) => ({ act: "state", state });

// ---- 转移表 ----
ok(eq(nextPetStep(P(0, "rest"), C()), S("standby")), "休息 → 待命");
ok(eq(nextPetStep(P(0, "rest"), C({ selected: 4 })), null), "休息：待命＋出战已满 4 只，不变");
ok(eq(nextPetStep(P(0, "standby"), C()), S("battle")), "待命 → 出战（没有别的出战宠）");
ok(eq(nextPetStep(P(0, "standby", { hp: 0 }), C()), null), "待命：HP 为 0 不能出战，不变");
ok(eq(nextPetStep(P(0, "standby"), C({ hasBattle: true })), S("rest")), "待命 → 休息（已经有出战宠，且这只不能骑）");
ok(eq(nextPetStep(P(0, "standby", { rideInfo: "ok" }), C({ hasBattle: true })), { act: "ride", swap: false }), "可骑的待命宠：出战位被占时 → 骑乘（新手人龙出战 + 老虎）");
ok(eq(nextPetStep(P(0, "standby", { rideInfo: "ok" }), C({ hasBattle: true, riding: 1 })), { act: "ride", swap: true }), "可骑的待命宠：出战位被占且骑着另一只 → 骑乘（换骑）");
ok(eq(nextPetStep(P(0, "standby", { rideInfo: "ok" }), C({ hasBattle: true, rideBlocked: 0 })), S("rest")), "可骑的待命宠：上次没骑成 → 休息");
ok(eq(nextPetStep(P(0, "standby", { rideInfo: "ok" }), C()), S("battle")), "可骑的待命宠：出战位空着时仍先出战，再骑乘");
ok(eq(nextPetStep(P(0, "battle", { rideInfo: "ok" }), C()), { act: "ride", swap: false }), "可骑：出战 → 骑乘");
ok(eq(nextPetStep(P(0, "battle", { rideInfo: "no" }), C()), S("rest")), "不能骑（no）：出战 → 休息，没有骑乘档");
ok(eq(nextPetStep(P(0, "battle", { rideInfo: "need:忠诚度 100" , rideable: true }), C()), S("rest")), "可骑的种类但条件还差（need:）：出战 → 休息");
ok(eq(nextPetStep(P(0, "battle", { rideInfo: "" }), C()), S("rest")), "rideInfo 为空：出战 → 休息");
ok(eq(nextPetStep(P(1, "battle", { rideInfo: "ok" }), C({ riding: 0 })), { act: "ride", swap: true }), "已骑着另一只：出战 → 骑乘（要换骑）");
ok(eq(nextPetStep(P(1, "battle", { rideInfo: "ok" }), C({ riding: 0, rideBlocked: 1 })), S("rest")), "上次想骑没成功：出战 → 休息，不卡住");
ok(eq(nextPetStep(P(1, "battle", { rideInfo: "ok" }), C({ rideBlocked: 2 })), { act: "ride", swap: false }), "别的格位的失败记号不影响这一只");
ok(eq(nextPetStep(P(0, "ride", { rideInfo: "ok" }), C({ riding: 0 })), S("rest")), "正在骑：骑乘 → 休息（下骑）");

// ---- 整圈：休息 → 待命 → 出战 → 骑乘 → 休息，同时模拟服务端 ----
{
  const win = (host: any) => new PetWindow(host);
  const mkHost = (pets: any[], riding: { v: number }) => {
    const sent: string[] = [];
    const state: any = { t: "Pets", battle: -1, ride: riding.v, pets };
    const host: any = {
      ui: new Proxy({ mouse: {}, texts: [] }, { get: (t: any, k: string) => (k in t ? t[k] : () => false) }),
      pets: () => state,
      setState: (slot: number, st: string) => { sent.push(`S${slot}:${st}`); },
      ride: (slot: number) => { sent.push(`R${slot}`); },
    };
    return { host, sent, state };
  };
  // 骑着另一只时换骑：先发 R-1（下骑），宠物栏回来确认下来后再发 R<slot>
  const pets = [P(0, "ride", { rideInfo: "ok" }), P(1, "battle", { rideInfo: "ok" })];
  const riding = { v: 0 };
  const { host, sent, state } = mkHost(pets, riding);
  const w: any = win(host);
  w.open = true;
  w.cycle(pets[1], 2);
  ok(eq(sent, ["R-1"]), `换骑第一步只发下骑（${sent.join(",")}）`);
  w.frame([]);
  ok(eq(sent, ["R-1"]), "宠物栏还没回来，不发第二步");
  // 服务端回新的宠物栏：0 号已下骑（休息）
  host.pets = () => ({ t: "Pets", battle: -1, ride: -1, pets: [P(0, "rest", { rideInfo: "ok" }), P(1, "battle", { rideInfo: "ok" })] });
  w.frame([]);
  ok(eq(sent, ["R-1", "R1"]), `宠物栏回来后发第二步骑上 1 号（${sent.join(",")}）`);
  // 服务端回新的宠物栏：1 号骑上
  host.pets = () => ({ t: "Pets", battle: -1, ride: 1, pets: [P(0, "rest", { rideInfo: "ok" }), P(1, "ride", { rideInfo: "ok" })] });
  w.frame([]);
  ok(w.rideBlocked === -1, "骑上了：没有失败记号");
}
{
  // 换骑，从待命直接换（出战位被别的宠物占着）：下骑回来后照样骑上
  const sent: string[] = [];
  let cur: any = { t: "Pets", battle: 1, ride: 2, pets: [P(0, "standby", { rideInfo: "ok" }), P(1, "battle"), P(2, "ride", { rideInfo: "ok" })] };
  const host: any = { ui: new Proxy({ mouse: {}, texts: [] }, { get: (t: any, k: string) => (k in t ? t[k] : () => false) }), pets: () => cur, setState: () => {}, ride: (s: number) => sent.push(`R${s}`) };
  const w: any = new PetWindow(host);
  w.open = true;
  w.cycle(cur.pets[0], 2);
  ok(eq(sent, ["R-1"]), "待命 + 出战位被占 + 骑着另一只：先下骑");
  cur = { t: "Pets", battle: 1, ride: -1, pets: [P(0, "standby", { rideInfo: "ok" }), P(1, "battle"), P(2, "rest", { rideInfo: "ok" })] };
  w.frame([]);
  ok(eq(sent, ["R-1", "R0"]), `下骑回来后从待命骑上（${sent.join(",")}）`);
}
{
  // 想骑却没成功（服务端没回新宠物栏，3 秒超时）：下一次点改成休息
  const pets = [P(1, "battle", { rideInfo: "ok" })];
  const sent: string[] = [];
  let nowMs = 0;
  const realNow = performance.now.bind(performance);
  (performance as any).now = () => nowMs;
  const state: any = { t: "Pets", battle: 1, ride: -1, pets };
  const host: any = {
    ui: new Proxy({ mouse: {}, texts: [] }, { get: (t: any, k: string) => (k in t ? t[k] : () => false) }),
    pets: () => state, setState: (s: number, st: string) => sent.push(`S${s}:${st}`), ride: (s: number) => sent.push(`R${s}`),
  };
  const w: any = new PetWindow(host);
  w.open = true;
  w.cycle(pets[0], 1);
  ok(eq(sent, ["R1"]), "出战 → 骑乘：发 R1");
  w.cycle(pets[0], 1);
  ok(eq(sent, ["R1"]), "等回应期间再点不重复发送");
  nowMs = 3500; w.frame([]);
  ok(w.rideBlocked === 1, "超时后仍是出战：记为没骑上");
  w.cycle(pets[0], 1);
  ok(eq(sent, ["R1", "S1:rest"]) && w.rideBlocked === -1, `再点一下改成休息（${sent.join(",")}）`);
  (performance as any).now = realNow;
}

if (fail) { console.log(`${fail} 项失败`); process.exit(1); }
console.log("全部通过");
