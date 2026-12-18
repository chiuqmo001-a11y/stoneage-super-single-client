// 智能战斗（aismart.ts smartChoose）的回归测试。运行：node client/test/aismart.test.ts
import { smartChoose, AiMemory, captureLine, newCaptureState, type CaptureState, type SmartFighter } from "../src/aismart.ts";
import { defaultAi, normalizeAi, pickFieldHeal, TARGET_POLICY_LABEL } from "../src/ai.ts";

(globalThis as any).localStorage ??= { getItem: () => null, setItem: () => {} };
let fail = 0;
const ok = (cond: boolean, what: string) => { console.log(`${cond ? "✓" : "✗"} ${what}`); if (!cond) fail++; };
const F = (slot: number, hp: number): SmartFighter => ({ slot, name: `u${slot}`, hp, maxHp: 100, mp: 50, level: 10, status: 0, gone: false });
const pet = { name: "宠", atk: 50, skills: [{ slot: 0, id: 1, name: "攻击", memo: "", field: 0, target: 1, func: "PETSKILL_NormalAttack", option: "" }] };
const ctx = (fighters: SmartFighter[]) => ({ me: 0, first: false, turn: 2, fighters: new Map(fighters.map((f) => [f.slot, f])),
  inv: [], myAtk: 40, pet, capturePlace: true, noEscape: false, mem: new AiMemory("test") });

// A5：主人倒下，人这回合没有指令（skip），宠物照常出手
{
  const cmd = smartChoose(defaultAi(), ctx([F(0, 0), F(5, 80), F(15, 60), F(16, 60)]));
  ok(cmd.kind === "skip", `主人倒下时人的指令是 skip（得到 ${cmd.kind}）`);
  ok(cmd.pet[0] >= 0 && cmd.pet[1] >= 10, `主人倒下时宠物照常对敌人出手（得到 ${cmd.pet.join(",")}）`);
}
// 主人站着：照常有人的指令
{
  const cmd = smartChoose(defaultAi(), ctx([F(0, 100), F(5, 80), F(15, 60)]));
  ok(cmd.kind !== "skip", `主人站着时有人的指令（得到 ${cmd.kind}）`);
}
// 人物固定防御（让宠物自己打来练宠）：宠物站着就防御；宠物倒下了就不再防御（不然没人出手，战斗打不完）
{
  const s = { ...defaultAi(), first: { kind: "guard" as const, name: "", target: "auto" as const }, then: { kind: "guard" as const, name: "", target: "auto" as const } };
  const a = smartChoose(s, ctx([F(0, 100), F(5, 80), F(15, 60)]));
  ok(a.kind === "guard", `宠物站着时人物照设定防御（得到 ${a.kind}）`);
  const b = smartChoose(s, ctx([F(0, 100), F(5, 0), F(15, 60)]));
  ok(b.kind !== "guard" && b.kind !== "skip", `宠物倒下后人物不再防御、自己出手（得到 ${b.kind}）`);
}
// 猛毒抓宠（三段式：先普攻压血 → 再上毒磨血 → 算得出有机会才抓）
{
  // 可抓线 = floor(sqrt(血量上限 × (8 + (我等级 − 它等级)/2)))；我等级 + 5 < 它等级 抓不了（-1）
  ok(captureLine(100, 10, 10) === 28, `血上限 100、同级：线 28（得到 ${captureLine(100, 10, 10)}）`);
  ok(captureLine(700, 79, 79) === 74, `血上限 700、同级：线 74（得到 ${captureLine(700, 79, 79)}）`);
  ok(captureLine(1500, 79, 79) === 109, `血上限 1500、同级：线 109（得到 ${captureLine(1500, 79, 79)}）`);
  ok(captureLine(700, 90, 80) === 95, `我比它高 10 级：括号 13，线 95（得到 ${captureLine(700, 90, 80)}）`);
  ok(captureLine(700, 80, 85) === 62, `我比它低 5 级：括号 5.5，线 62（得到 ${captureLine(700, 80, 85)}）`);
  ok(captureLine(700, 79, 85) === -1, "我等级 + 5 < 它等级：抓不了（-1）");
  ok(captureLine(1, 10, 10) === 2 && captureLine(0, 10, 10) === 1, "血上限极小时线至少 1");

  const spear = { slot: 2, name: "新手猛毒枪", magic: "猛毒的精灵 Lv4", magicFunc: "MAGIC_StatusChange", magicMp: 0, magicTarget: 1, magicOption: "毒 turn 4  成 30", magicField: 1 } as any;
  const poison = { ...defaultAi(), capture: true, captureAnyLv: true, capturePlan: 1 as const, escape: false }; // 关掉「打不过逃跑」，只看抓宠这一段
  const mercy = { ...pet, skills: [...pet.skills, { slot: 1, id: 9, name: "手下留情", memo: "", field: 0, target: 1, func: "PETSKILL_ShowMercy", option: "" }] };
  // 我 Lv85、艾蜜 Lv79 血上限 700 → 线 87；myAtk 400 → 预估平均一下 200、没有记录时最大值按 400，血要 > 400×1.2 = 480 才压血
  const memWith = (maxHit?: number) => { const m = new AiMemory("test"); if (maxHit !== undefined) { m.act["me:attack"] = [maxHit / 2, 30]; m.maxHit["me:attack"] = maxHit; } return m; };
  const cx = (hp: number, o: { atk?: number; myLv?: number; lv?: number; maxHp?: number; status?: number; inv?: any[]; turn?: number; state?: CaptureState; maxHit?: number; pet?: any; noEscape?: boolean; others?: SmartFighter[] } = {}) => ({
    ...ctx([{ ...F(0, 100), level: o.myLv ?? 85 }, F(5, 80), { ...F(15, hp), name: "艾蜜", maxHp: o.maxHp ?? 700, level: o.lv ?? 79, status: o.status ?? 0 }, ...(o.others ?? [])]),
    myAtk: o.atk ?? 400, inv: o.inv ?? [spear], turn: o.turn ?? 2, capState: o.state, mem: memWith(o.maxHit), pet: o.pet ?? pet, noEscape: o.noEscape ?? false });
  const cmdOf = (hp: number, o = {}, s = poison) => smartChoose(s, cx(hp, o));

  // 1. 血量 ≤ 可抓线：丢捕捉
  { const c = cmdOf(80); ok(c.kind === "capture" && c.target === 15, `血 80 ≤ 线 87：丢捕捉（得到 ${c.kind} ${c.label}）`); }
  { const c = cmdOf(87); ok(c.kind === "capture", `血 = 线：丢捕捉（得到 ${c.kind}）`); }
  // 2. 血量 > 线、一下打不死：普攻压血（不用另外设控血线）
  { const c = cmdOf(600); ok(c.kind === "attack" && c.target === 15 && c.key === "me:attack", `血 600、一下打不死：普攻压血（得到 ${c.kind} ${c.label}）`); }
  { const c = cmdOf(481); ok(c.kind === "attack", `没有记录、最大值按 400：血 481 > 480 压血（得到 ${c.kind}）`); }
  { const c = cmdOf(480); ok(c.kind === "magic", `血 480 不够安全（480 不 < 480）：放毒，不压血（得到 ${c.kind}）`); }
  // 记忆里记着打出过的最大单下（会心一击也算）：最大 400 时血 450 不压血；最大 250 时血 301 才压血
  ok(cmdOf(450, { maxHit: 400 }).kind === "magic", "记到最大一下 400：血 450 再打可能打死，放毒");
  ok(cmdOf(301, { maxHit: 250 }).kind === "attack" && cmdOf(300, { maxHit: 250 }).kind === "magic", "记到最大一下 250：血 301 压血、300 不压");
  // 记忆会记最大值（会心一击算进去），存档读得回来
  {
    const m = new AiMemory("t2"), ev = (d: number, r = "normal") => ({ actor: 0, target: 15, damage: d, result: r, kind: "attack" });
    m.observe([ev(100), ev(252, "critical"), ev(0, "miss"), ev(180)], () => "艾蜜", (s) => s < 10, 0, "me:attack", "");
    ok(m.getMax("me:attack") === 252, `最大单下含会心一击 252（得到 ${m.getMax("me:attack")}）`);
    ok(m.getMax("me:magic") === undefined, "没记录时回 undefined");
  }
  // 3. 血量 > 线、再打可能打死：没中毒放毒；中毒了防御、不丢捕捉
  { const c = cmdOf(250); ok(c.kind === "magic" && c.item === 2 && c.target === 15, `血 250、再打可能打死、没中毒：放毒（得到 ${c.kind} ${c.label}）`); }
  { const c = cmdOf(250, { status: 1 }); ok(c.kind === "guard", `已中毒：人物防御等毒掉血（得到 ${c.kind} ${c.label}）`); }
  { const c = cmdOf(300); ok(c.kind === "magic", `血 300 刚好不算安全（300 ≥ 200×1.5）：放毒（得到 ${c.kind}）`); }
  // 控血线：压血目标取「控血线」和「可抓线」较低的那个；myAtk 20 → 预估一下 10，血 > 15 才打得动
  {
    const lo = { ...poison, captureHpPct: 5 }, hi = { ...poison, captureHpPct: 20 };
    ok(cmdOf(60, { atk: 20 }).kind === "capture", "没设控血线：血 60 ≤ 线 87，直接抓");
    ok(cmdOf(60, { atk: 20 }, lo).kind === "attack", "控血线 5%（35 血）比可抓线低：血 60 继续压血");
    ok(cmdOf(60, { atk: 20 }, hi).kind === "capture", "控血线 20%（140 血）比可抓线高：取可抓线，血 60 直接抓");
    ok(cmdOf(10, { atk: 20 }, lo).kind === "capture", "血 10 已在线下、再打可能打死：抓");
  }
  // 太强的角色（一下就打死）：不普攻、走放毒；中毒后防御
  { const c = cmdOf(700, { atk: 4000 }); ok(c.kind === "magic", `一下打死的角色满血艾蜜：不普攻、放毒（得到 ${c.kind} ${c.label}）`);
    ok(cmdOf(700, { atk: 4000, status: 1 }).kind === "guard", "已中毒：防御"); }
  // 小怪：1 级宠血少，线 ≥ 血上限，直接抓（不放毒、不普攻）
  { const c = cmdOf(20, { maxHp: 20, lv: 1, myLv: 90, atk: 4000 }); ok(c.kind === "capture", `1 级小怪：直接抓（得到 ${c.kind} ${c.label}）`); }
  // 中等目标（Lv40、血 300、我 Lv60）：线 = floor(sqrt(300×18)) = 73
  ok(captureLine(300, 60, 40) === 73, "中等目标线 73");
  ok(cmdOf(300, { maxHp: 300, lv: 40, myLv: 60, atk: 200 }).kind === "attack", "中等目标满血：先压血");
  ok(cmdOf(70, { maxHp: 300, lv: 40, myLv: 60, atk: 200 }).kind === "capture", "中等目标血 70 ≤ 73：抓");
  // 等级差太多：提示一句、该逃就逃；不能逃的战斗（PK / 事件）只提示、不丢捕捉
  {
    const c = cmdOf(300, { myLv: 70 }); ok(c.kind === "escape" && c.chat.some((t) => t.includes("等级差太多")), `等级差超过 5：提示并逃跑（得到 ${c.kind} ${c.chat.join("|")}）`);
    const d = cmdOf(300, { myLv: 70, noEscape: true }); ok(d.kind !== "escape" && d.kind !== "capture" && d.chat.some((t) => t.includes("等级差太多")), "不能逃的战斗：只提示、不丢捕捉");
  }
  // 宠物有手下留情：维持原做法（没中毒先放毒、中毒了才抓），不压血
  {
    const a = cmdOf(600, { pet: mercy });
    ok(a.kind === "magic" && a.pet[0] === 1 && a.pet[1] === 15, `手下留情：满血先放毒、宠物手下留情打目标（得到 ${a.kind} ${a.pet}）`);
    ok(cmdOf(300, { pet: mercy }).kind === "magic", "手下留情：血 43%、没中毒，沿用旧做法继续放毒");
    ok(cmdOf(100, { pet: mercy }).kind === "capture", "手下留情：血 14%（≤ 四分之一），沿用旧做法直接抓");
    ok(cmdOf(100, { pet: mercy, status: 1 }).kind === "capture" && cmdOf(600, { pet: mercy, status: 1 }).label.includes("手下留情"), "手下留情：中毒了就抓（配合手下留情）");
  }
  // 防呆：连续放毒 6 次都没中毒 → 提示一句，这一场之后每回合直接抓；同一回合被问两次不重复计数
  {
    const st = newCaptureState();
    let allMagic = true;
    for (let t = 2; t <= 7; t++) {
      const a = smartChoose(poison, cx(250, { turn: t, state: st })), b = smartChoose(poison, cx(250, { turn: t, state: st })); // 人物、宠物各问一次
      if (a.kind !== "magic" || b.kind !== "magic") allMagic = false;
    }
    ok(allMagic && st.casts === 6, `连放 6 次（每回合问两次）：计 6 次（得到 ${st.casts}）`);
    // 第 7 次：血还在可抓线（87）以上 → 提示「毒一直放不上，这一场放弃」并逃跑，不空丢捕捉
    const g = smartChoose(poison, cx(250, { turn: 8, state: st }));
    ok(g.kind === "escape" && st.giveUp && g.chat.some((t) => t.includes("毒一直放不上，这一场放弃")), `第 7 次血 250 > 线：提示并逃跑（得到 ${g.kind} ${g.chat.join("|")}）`);
    ok(smartChoose(poison, cx(250, { turn: 8, state: st })).kind === "escape", "同一回合被问第二次结果一致");
    ok(smartChoose(poison, cx(600, { turn: 9, state: st })).kind === "escape", "放弃以后血厚的照样逃跑，不压血、不放毒、不丢捕捉");
    ok(smartChoose(poison, cx(80, { turn: 9, state: st })).kind === "capture", "放弃以后血已在可抓线以下（80 ≤ 87）：照常丢捕捉");
    // 不能逃的战斗：才退回丢捕捉
    const st3 = newCaptureState(); st3.casts = 6; st3.target = 15;
    const h = smartChoose(poison, cx(250, { turn: 4, state: st3, noEscape: true }));
    ok(h.kind === "capture" && h.chat.some((t) => t.includes("毒一直放不上")), `不能逃的战斗：提示后丢捕捉（得到 ${h.kind}）`);
    // 中间见到中毒就从头算
    const st2 = newCaptureState();
    for (let t = 2; t <= 4; t++) smartChoose(poison, cx(250, { turn: t, state: st2 }));
    ok(smartChoose(poison, cx(250, { turn: 5, state: st2, status: 1 })).kind === "guard" && st2.casts === 0, "中毒了：连放次数归零");
    let again = true;
    for (let t = 6; t <= 11; t++) if (smartChoose(poison, cx(250, { turn: t, state: st2 })).kind !== "magic") again = false;
    ok(again && !st2.fallback, "归零后又能连放 6 次");
  }
  // 防呆：没有毒精灵 / 气不够 → 提示原因，直接抓，不卡住
  {
    const st = newCaptureState();
    const a = smartChoose(poison, cx(250, { turn: 2, state: st, inv: [] }));
    ok(a.kind === "capture" && st.fallback && a.chat.some((t) => t.includes("没有可用的毒精灵")), `没有毒精灵：提示并直接抓（得到 ${a.kind} ${a.chat.join("|")}）`);
    const b = smartChoose(poison, cx(250, { turn: 3, state: st, inv: [spear] }));
    ok(b.kind === "magic", `下一回合有毒可放了（例如气补回来了）：接着放毒，不再硬抓（得到 ${b.kind}）`);
    // 一直没有毒、血压不下去（250 > 线 87）：直接抓 10 次还没抓到就逃，不在一场里抓几百回合；同一回合问两次不重复计数
    const fb = newCaptureState();
    let grabs = 0;
    for (let t = 2; t <= 11; t++) {
      const x = smartChoose(poison, cx(250, { turn: t, state: fb, inv: [] })), y = smartChoose(poison, cx(250, { turn: t, state: fb, inv: [] }));
      if (x.kind === "capture" && y.kind === "capture") grabs++;
    }
    ok(grabs === 10 && fb.fbGrabs === 10, `没毒时直接抓 10 次（得到 ${grabs} / ${fb.fbGrabs}）`);
    const e = smartChoose(poison, cx(250, { turn: 12, state: fb, inv: [] }));
    ok(e.kind === "escape" && e.chat.some((t) => t.includes("直接抓了 10 次都没抓到")), `第 11 次：提示并逃跑（得到 ${e.kind} ${e.chat.join("|")}）`);
    ok(smartChoose(poison, cx(80, { turn: 13, state: fb, inv: [] })).kind === "capture", "血已在可抓线以下（80 ≤ 87）：照常抓");
    ok(smartChoose(poison, cx(250, { turn: 13, state: fb, inv: [], noEscape: true })).kind === "capture", "不能逃的战斗：继续抓");
    // 没毒但普攻打不死（血 700、最大一下 250）：方案 1 照样先普攻压血
    ok(smartChoose(poison, cx(700, { turn: 2, state: newCaptureState(), inv: [], maxHit: 250 })).kind === "attack", "没毒也先压血");
    const c = cx(250, { turn: 2, state: newCaptureState(), inv: [{ ...spear, magicMp: 30 }] }); // 枪要 30 气，人物只剩 10
    c.fighters.get(0)!.mp = 10;
    const d = smartChoose(poison, c);
    ok(d.kind === "capture" && d.chat.some((t) => t.includes("气不够")), `气不够放毒：提示并直接抓（得到 ${d.kind} ${d.chat.join("|")}）`);
  }
  // 出战宠这回合做什么沿用原逻辑：不打抓宠目标（只剩它就不出手打它，还有别的敌人就打别的）
  {
    const alone = smartChoose(poison, cx(600));
    ok(alone.pet[1] !== 15, `只剩抓宠目标：宠物不打它（得到 ${alone.pet}）`);
    const withOther = smartChoose(poison, cx(600, { others: [{ ...F(16, 60), name: "杂兵" }] }));
    ok(withOther.pet[0] >= 0 && withOther.pet[1] === 16, `还有别的敌人：宠物打别的（得到 ${withOther.pet}）`);
  }
}
// 捉宠方案 2「直接放毒」/ 3「直接抓」+ 旧设置换算
{
  const spear = { slot: 2, name: "新手猛毒枪", magic: "猛毒的精灵 Lv4", magicFunc: "MAGIC_StatusChange", magicMp: 0, magicTarget: 1, magicOption: "毒 turn 4  成 30", magicField: 1 } as any;
  const fog = { slot: 3, name: "毒雾枪", magic: "毒雾的精灵 Lv4", magicFunc: "MAGIC_StatusChange", magicMp: 0, magicTarget: 3, magicOption: "毒 turn 4  成 30", magicField: 1 } as any;
  const sleepy = { slot: 4, name: "昏睡枪", magic: "昏睡的精灵 Lv4", magicFunc: "MAGIC_StatusChange", magicMp: 0, magicTarget: 1, magicOption: "眠 turn 3  成 30", magicField: 1 } as any;
  const mercy = { ...pet, skills: [...pet.skills, { slot: 1, id: 9, name: "手下留情", memo: "", field: 0, target: 1, func: "PETSKILL_ShowMercy", option: "" }] };
  const base = { ...defaultAi(), capture: true, captureAnyLv: true, escape: false };
  const p1 = { ...base, capturePlan: 1 as const }, p2 = { ...base, capturePlan: 2 as const }, p3 = { ...base, capturePlan: 3 as const };
  // 我 Lv85、艾蜜 Lv79 血上限 700 → 可抓线 87；myAtk 400 → 没有记录时最大一下按 400
  const cx = (hp: number, o: { atk?: number; myLv?: number; lv?: number; maxHp?: number; status?: number; inv?: any[]; turn?: number; state?: CaptureState; pet?: any; noEscape?: boolean } = {}) => ({
    ...ctx([{ ...F(0, 100), level: o.myLv ?? 85 }, F(5, 80), { ...F(15, hp), name: "艾蜜", maxHp: o.maxHp ?? 700, level: o.lv ?? 79, status: o.status ?? 0 }]),
    myAtk: o.atk ?? 400, inv: o.inv ?? [spear], turn: o.turn ?? 2, capState: o.state, pet: o.pet ?? pet, noEscape: o.noEscape ?? false });
  const run = (s: any, hp: number, o = {}) => smartChoose(s, cx(hp, o));

  // 方案 3：不打、不放毒，每回合直接丢捕捉（控血不起作用；中毒与否、血多厚都一样）
  for (const hp of [700, 300, 80]) {
    for (const thr of [5, 50, 100]) {
      const c = run({ ...p3, captureHpPct: thr }, hp);
      ok(c.kind === "capture" && c.target === 15 && c.label === "抓宠：艾蜜" && c.pet.join() === "-1,-1", `方案 3 血 ${hp} 控血 ${thr}：直接抓（得到 ${c.kind} ${c.label}）`);
    }
  }
  ok(run(p3, 700, { status: 1 }).kind === "capture", "方案 3 目标中了毒也照样抓");
  ok(run(p3, 700, { inv: [] }).kind === "capture" && run(p3, 700, { inv: [] }).chat.length === 0, "方案 3 没有毒精灵也不提示");
  ok(run(p3, 20, { maxHp: 20, lv: 1, myLv: 90, atk: 4000 }).kind === "capture", "方案 3 抓 1 级宠：直接抓");
  { const c = run(p3, 700, { pet: mercy }); ok(c.kind === "capture" && c.label.includes("手下留情") && c.pet[0] === 1 && c.pet[1] === 15, `方案 3 + 手下留情：直接抓、宠物手下留情（得到 ${c.label} ${c.pet}）`); }
  { const c = run(p3, 300, { myLv: 70 }); ok(c.kind === "escape" && c.chat.some((t) => t.includes("等级差太多")), `方案 3 人物低 5 级以上：照样提示并逃跑（得到 ${c.kind}）`); }
  ok(run(p3, 300, { myLv: 70, noEscape: true }).kind !== "escape", "方案 3 不能逃的战斗：不逃");

  // 方案 2：不普攻，没中毒就放毒、中毒了防御，血到「控血线与可抓线较低者」以下才丢捕捉
  // 回合序列：满血（放毒）→ 毒上了（防御）→ 毒掉血仍在线上（防御）→ 血到线下（抓）；全程没有普攻
  {
    const seq: [number, number][] = [[700, 0], [650, 1], [500, 1], [300, 1], [80, 1]]; // [血, 状态]；控血 50% = 350，可抓线 87 → 目标 87
    const kinds = seq.map(([hp, st]) => run({ ...p2, captureHpPct: 50 }, hp, { status: st }).kind);
    ok(kinds.join() === "magic,guard,guard,guard,capture", `方案 2 回合序列（得到 ${kinds.join()}）`);
    ok(!kinds.includes("attack"), "方案 2 全程不普攻");
  }
  // 太弱的目标一下打不死、血又在线上：方案 2 也不普攻（方案 1 才会）
  ok(run(p2, 600, { atk: 20 }).kind === "magic" && run(p1, 600, { atk: 20 }).kind === "attack", "同样 600 血、一下打不死：方案 1 压血，方案 2 放毒");
  // 控血线比可抓线低时，方案 2 等到控血线以下才抓：控血 5% = 35 血
  ok(run({ ...p2, captureHpPct: 5 }, 80, { status: 1 }).kind === "guard", "方案 2 控血 5%（35）：血 80 虽在可抓线 87 以下，还要继续等毒");
  ok(run({ ...p2, captureHpPct: 5 }, 35, { status: 1 }).kind === "capture", "方案 2 控血 5%：血 35 抓");
  ok(run({ ...p2, captureHpPct: 5 }, 80).kind === "magic", "方案 2 控血 5%、血 80 没中毒：放毒");
  // 控血线比可抓线高时取可抓线：控血 50%、血 300（< 350）但还在可抓线 87 之上 → 不抓
  ok(run(p2, 300, { status: 1 }).kind === "guard", "方案 2 控血 50%：血 300 在可抓线 87 之上，继续等毒");
  ok(run({ ...p2, captureHpPct: 100 }, 80).kind === "capture", "方案 2 控血 100%（不控血）：血 80 ≤ 可抓线，抓");
  // 1 级宠、小怪：方案 1 直接抓；方案 2 控血 50% 线 10：血 20 先放毒（用户自己选的）
  ok(run(p1, 20, { maxHp: 20, lv: 1, myLv: 90, atk: 4000 }).kind === "capture", "方案 1 抓 1 级宠：不普攻、直接抓");
  // 毒的挑法：猛毒（单体）优先，没有才用毒雾；昏睡之类不再是选项，也不会被当成毒
  { const c = run(p2, 700, { inv: [fog, spear] }); ok(c.kind === "magic" && c.item === 2 && c.target === 15, `方案 2 猛毒优先（得到 item ${c.item} → ${c.target}）`); }
  { const c = run(p2, 700, { inv: [fog] }); ok(c.kind === "magic" && c.item === 3 && c.target === 21, `方案 2 没有猛毒用毒雾：打全体（得到 item ${c.item} → ${c.target}）`); }
  { const c = run(p1, 250, { inv: [fog] }); ok(c.kind === "magic" && c.item === 3, `方案 1 没有猛毒用毒雾（得到 ${c.kind} item ${c.item}）`); }
  { const c = run(p2, 700, { inv: [sleepy] }); ok(c.kind === "capture" && c.chat.some((t) => t.includes("没有可用的毒精灵")), `只有昏睡精灵不当毒用：提示没毒精灵、直接抓（得到 ${c.kind}）`); }
  // 方案 2 的退路与方案 1 一致：没有毒精灵 / 气不够 → 提示并直接抓；连放 6 次放不上 → 放弃（线上逃、线下抓）；等级差太多 → 逃
  {
    const st = newCaptureState();
    const a = run(p2, 700, { state: st, inv: [] });
    ok(a.kind === "capture" && st.fallback && a.chat.some((t) => t.includes("没有可用的毒精灵")), "方案 2 没有毒精灵：提示并直接抓");
    ok(run(p2, 700, { state: st, turn: 3, inv: [] }).kind === "capture", "方案 2 还是没毒：接着直接抓");
    ok(run(p2, 700, { state: st, turn: 4 }).kind === "magic", "方案 2 有毒可放了：接着放毒");
    const lowMp = cx(700, { state: newCaptureState(), inv: [{ ...spear, magicMp: 30 }] }); lowMp.fighters.get(0)!.mp = 10;
    const b = smartChoose(p2, lowMp);
    ok(b.kind === "capture" && b.chat.some((t) => t.includes("气不够")), "方案 2 气不够：提示并直接抓");
    const g = newCaptureState();
    for (let t = 2; t <= 7; t++) ok(run(p2, 700, { state: g, turn: t }).kind === "magic", `方案 2 第 ${t - 1} 次放毒`);
    const r = run(p2, 700, { state: g, turn: 8 });
    ok(r.kind === "escape" && g.giveUp && r.chat.some((t) => t.includes("毒一直放不上")), `方案 2 连放 6 次没中：放弃并逃跑（得到 ${r.kind}）`);
    ok(run(p2, 80, { state: g, turn: 9 }).kind === "capture", "方案 2 放弃以后血在可抓线以下：抓");
    ok(run(p2, 700, { state: g, turn: 9, noEscape: true }).kind === "capture", "方案 2 放弃以后不能逃的战斗：直接抓");
    const lv = run(p2, 300, { myLv: 70 }); ok(lv.kind === "escape" && lv.chat.some((t) => t.includes("等级差太多")), "方案 2 等级差太多：提示并逃跑");
  }
  // 手下留情（方案 1、2 一样）：人物不普攻；没中毒、血在 25% 以上先放毒，中毒了或血在 25% 以下就抓；宠物手下留情打目标
  for (const [nm, pl] of [["方案 1", p1], ["方案 2", p2]] as const) {
    const a = run(pl, 600, { pet: mercy });
    ok(a.kind === "magic" && a.pet[0] === 1 && a.pet[1] === 15, `${nm} + 手下留情：满血先放毒、宠物手下留情（得到 ${a.kind} ${a.pet}）`);
    ok(run(pl, 300, { pet: mercy }).kind === "magic", `${nm} + 手下留情：血 43%、没中毒，继续放毒`);
    ok(run(pl, 100, { pet: mercy }).kind === "capture", `${nm} + 手下留情：血 14% 直接抓`);
    ok(run(pl, 600, { pet: mercy, status: 1 }).label.includes("手下留情"), `${nm} + 手下留情：中毒了就抓`);
    ok(run(pl, 600, { pet: mercy, atk: 20 }).kind !== "attack", `${nm} + 手下留情：人物不普攻`);
  }

  // 旧设置换算：捉宠魔法不管原来选什么都 → 方案 1（默认）；控血 100（旧默认）→ 50，设过别的值保留
  const old = (mag: string, hp: number) => normalizeAi({ v: 2, captureMagic: mag, captureHpPct: hp });
  ok(old("猛毒", 100).capturePlan === 1, "旧：猛毒 → 方案 1");
  ok(old("昏睡", 100).capturePlan === 1 && old("石化", 100).capturePlan === 1 && old("麻痹", 100).capturePlan === 1, "旧：昏睡 / 石化 / 麻痹 → 方案 1");
  ok(old("", 100).capturePlan === 1, "旧：关闭（旧默认）→ 当作没设过，方案 1");
  ok(old("猛毒", 100).captureHpPct === 50, "旧：控血 100 当作没设过 → 50");
  ok(old("", 40).captureHpPct === 40 && old("猛毒", 45).captureHpPct === 45, "旧：设过 40 / 45 的保留");
  ok(normalizeAi({ v: 2 }).capturePlan === 1 && normalizeAi({ v: 2 }).captureHpPct === 50, "没有这两个字段：默认方案 1、控血 50");
  ok(defaultAi().capturePlan === 1 && defaultAi().captureHpPct === 50, "预设：方案 1、控血 50%");
  ok(normalizeAi({ v: 2, capturePlan: 2, captureHpPct: 100 }).capturePlan === 2 && normalizeAi({ v: 2, capturePlan: 2, captureHpPct: 100 }).captureHpPct === 100, "新存档：方案 2、控血 100（特意设的）原样保留");
  ok(normalizeAi({ v: 2, capturePlan: 9, captureMagic: "" }).capturePlan === 1, "新字段不合法：退回默认的方案 1");
  ok(!("captureMagic" in normalizeAi({ v: 2, captureMagic: "猛毒" })), "换算后不再带旧字段");
}
// C1：「用精灵进攻」勾了才放精灵（预设不勾，照目标策略集火普攻，分身队合击不受影响）；勾了也要比集火那一下划算才放
{
  const mob = (slot: number, hp = 60): SmartFighter => ({ ...F(slot, hp), name: `怪${slot}` });
  const fighters = [F(0, 100), F(5, 80), mob(15), mob(16), mob(17), mob(18)];
  const group = { slot: 2, name: "火枪", magic: "火焰精灵", magicFunc: "MAGIC_AttMagic", magicMp: 10, magicTarget: 3, magicOption: "", magicField: 0 } as any;
  const single = { slot: 3, name: "冰枪", magic: "冰冻精灵", magicFunc: "MAGIC_AttMagic", magicMp: 10, magicTarget: 1, magicOption: "", magicField: 0 } as any;
  const cx = (inv: any[]) => ({ ...ctx(fighters), inv, noEscape: true }); // 4 打 2 会触发打不过逃跑，这里只看出手
  const off = smartChoose(defaultAi(), cx([group, single]));
  ok(off.kind === "attack" && off.target === 17, `预设不勾：集火前排第一只 17（得到 ${off.kind} ${off.target}）`);
  const on = { ...defaultAi(), magic: true };
  const a = smartChoose(on, cx([group]));
  ok(a.kind === "magic" && a.item === 2 && a.target === 21, `勾了、全体精灵能打 4 只：放全体精灵（得到 ${a.kind} ${a.item} ${a.target}）`);
  const b = smartChoose(on, cx([single]));
  ok(b.kind === "attack" && b.target === 17, `勾了、只有单体精灵（比普攻弱）：照样集火普攻（得到 ${b.kind} ${b.target}）`);
  // 还没放过时照参数「属性|威力|魔法等级」估一下打多少：威力大的单体精灵比普攻划算就放
  const strong = { ...single, magicOption: "水|250|4" };
  const d = smartChoose(on, cx([strong]));
  ok(d.kind === "magic" && d.item === 3, `勾了、单体精灵威力大（估 175 > 普攻 20）：放精灵（得到 ${d.kind} ${d.item}）`);
  ok(smartChoose(defaultAi(), cx([strong])).kind === "attack", "不勾就算精灵再强也不放");
  const fixed = { ...on, then: { kind: "attack" as const, name: "", target: "auto" as const } };
  const c = smartChoose(fixed, cx([group]));
  // 2026-12-01：「智能判断」选项拿掉了，普通攻击就是预设行动；勾了「用精灵进攻」照样拿攻击精灵来比，不勾才只普攻
  ok(c.kind === "magic", `常规回合普通攻击、勾了用精灵进攻：照样放划算的精灵（得到 ${c.kind}）`);
  ok(smartChoose({ ...fixed, magic: false }, cx([group])).kind === "attack", "常规回合普通攻击、没勾用精灵进攻：只普攻");
}
// 宠物栏满了：不把抓宠目标当普通怪打死（battle.ts 把 petFull 和 capturePlace 分开传）
{
  const target = (name: string, lv = 1): SmartFighter => ({ ...F(15, 100), name, level: lv });
  const fx = (o: { petFull?: boolean; capturePlace?: boolean; noEscape?: boolean; state?: CaptureState; enemies?: SmartFighter[] } = {}) => ({
    ...ctx([F(0, 100), F(5, 80), ...(o.enemies ?? [target("艾蜜")])]),
    petFull: o.petFull ?? true, capturePlace: o.capturePlace ?? true, noEscape: o.noEscape ?? false, capState: o.state });
  const named = { ...defaultAi(), capture: true, captureName: "艾蜜", capturePlan: 3 as const, escape: false };
  const any = { ...defaultAi(), capture: true, captureName: "", capturePlan: 3 as const, escape: false };

  // 指定宠名 + 栏满 + 目标在场：提示、逃跑，不攻击它
  {
    const c = smartChoose(named, fx());
    ok(c.kind === "escape" && c.pet[0] === -1 && c.pet[1] === -1, `指定宠名、栏满：这一场逃跑，宠物也不出手（得到 ${c.kind} ${c.label} pet=${c.pet.join(",")}）`);
    ok(c.chat.includes("[ASSA] 宠物栏满了，抓不了：艾蜜"), `提示「宠物栏满了，抓不了：艾蜜」（得到 ${c.chat.join("|")}）`);
  }
  // 每场最多提示一次（battle.ts 每场新建 capState；人物、宠物各问一次也只说一次）
  {
    const st = newCaptureState();
    const a = smartChoose(named, fx({ state: st })), b = smartChoose(named, fx({ state: st }));
    ok(a.chat.length === 1 && b.chat.length === 0 && b.kind === "escape", `同一场第二次问不重复提示、仍然逃跑（${a.chat.length}/${b.chat.length} ${b.kind}）`);
  }
  // 不能逃的战斗：提示一句，照旧打（不是抓、也不是逃）
  {
    const c = smartChoose(named, fx({ noEscape: true }));
    ok(c.kind !== "escape" && c.kind !== "capture" && c.chat.some((t) => t.includes("宠物栏满了，抓不了：艾蜜")), `不能逃的战斗：提示后照旧打（得到 ${c.kind}）`);
  }
  // 没指定宠名（抓任意 1 级）：提示「这场不抓」，行为和以前一样（等于这里不抓：普通进攻），每场一次
  {
    const st = newCaptureState();
    const c = smartChoose(any, fx({ state: st })), old = smartChoose(any, fx({ petFull: false, capturePlace: false }));
    ok(c.chat.includes("[ASSA] 宠物栏满了，这场不抓"), `没指定宠名：提示「宠物栏满了，这场不抓」（得到 ${c.chat.join("|")}）`);
    ok(c.kind === old.kind && c.target === old.target && c.kind === "attack", `没指定宠名：行为照旧，普通进攻（${c.kind}/${old.kind}）`);
    ok(smartChoose(any, fx({ state: st })).chat.length === 0, "没指定宠名：同一场不重复提示");
  }
  // 栏没满：照旧抓；没有符合条件的目标：不提示、照旧（指定宠名没目标 → 原来就是打）
  {
    const c = smartChoose(named, fx({ petFull: false }));
    ok(c.kind === "capture" && c.target === 15 && c.chat.length === 0, `栏没满：照常抓，不提示（得到 ${c.kind} ${c.chat.join("|")}）`);
    const n = smartChoose(named, fx({ enemies: [target("别的怪")] }));
    ok(n.kind === "attack" && n.chat.length === 0, `栏满但场上没有目标宠：不提示、照旧打（得到 ${n.kind} ${n.chat.join("|")}）`);
    const lv = smartChoose(named, fx({ enemies: [target("艾蜜", 30)] }));
    ok(lv.kind === "attack" && lv.chat.length === 0, `栏满、同名但不是 1 级（没勾任意等级）：不算目标，不提示（得到 ${lv.kind}）`);
  }
  // 「一场只抓一只」/ 区域限制（capturePlace=false）的语意不变：栏满也不提示、不逃跑
  {
    const c = smartChoose(named, fx({ capturePlace: false }));
    ok(c.kind === "attack" && c.chat.length === 0, `capturePlace=false（已抓到一只 / 区域限制）：不受栏满处理影响（得到 ${c.kind} ${c.chat.join("|")}）`);
  }
}
// 「智能评估」并入「前排优先」：选单只剩前排优先，旧存档的 auto 读成 front
{
  ok(!("auto" in TARGET_POLICY_LABEL) && TARGET_POLICY_LABEL.front === "前排优先", "目标策略选单没有「智能评估」");
  ok(normalizeAi({ ...defaultAi(), targetPolicy: "auto" }).targetPolicy === "front", "旧存档的智能评估读成前排优先");
}
// 补血用什么（脚本 heal、ASSA 原地补 / 战后补共用 pickFieldHeal）：滋润优先；补宠物不用治愈；任务道具、回气的不吃；没气不放精灵
{
  const meat = { slot: 9, name: "大片的肉", memo: "耐久力回复 90", usable: true, flags: 0 } as any;
  const quest = { slot: 10, name: "任务的肉", memo: "耐久力回复 90", usable: true, flags: 64 } as any;
  const mpDrink = { slot: 11, name: "气力药", memo: "气力回复 50", usable: true, flags: 0 } as any;
  const cure = { slot: 1, name: "治愈枪", magicFunc: "MAGIC_Recovery", magicMp: 20, magicField: 0 } as any;
  const other = { slot: 2, name: "滋润铠", magicFunc: "MAGIC_OtherRecovery", magicMp: 30, magicField: 0 } as any;
  const battleOnly = { slot: 3, name: "战斗专用", magicFunc: "MAGIC_OtherRecovery", magicMp: 0, magicField: 1 } as any;
  const pick = (inv: any[], mp: number, forPet: boolean, opt = {}) => { const h = pickFieldHeal(inv, mp, forPet, opt); return h ? `${h.kind}:${h.it.slot}` : "none"; };
  ok(pick([cure, other, meat], 100, false) === "magic:2", "补自己：滋润优先");
  ok(pick([cure, meat], 100, true) === "item:9", "补宠物：治愈不能用，吃肉");
  ok(pick([cure, other, meat], 25, false) === "magic:1", "气只够治愈：补自己放治愈");
  ok(pick([cure, other, meat], 10, false) === "item:9", "气不够：吃肉");
  ok(pick([battleOnly, quest, mpDrink], 100, false) === "none", "战斗专用精灵、任务道具、回气药都不拿来平时补血");
  ok(pick([other, meat], 100, false, { magic: false }) === "item:9", "关掉精灵只吃肉");
  ok(pick([other, meat], 100, false, { item: false, magic: false }) === "none", "两个都关就不补");
  ok(pick([meat, { ...meat, slot: 12 }], 0, true, { skip: new Set([9]) }) === "item:12", "这一轮补过别人的那块不重复拿");
}
// 只打指定的敌人（例：刷灵石只打「灵兽」），场上没有就逃跑；有就照常打。遇到就逃的敌人、不能逃的战斗、留空不限也一并守住。
{
  const E = (slot: number, name: string): SmartFighter => ({ ...F(slot, 60), name });
  const only = { ...defaultAi(), onlyFightNames: "灵兽", escape: false };
  const a = smartChoose(only, ctx([F(0, 100), F(5, 80), E(15, "乌力"), E(16, "克克尔")]));
  ok(a.kind === "escape" && a.label.includes("没有要打的敌人"), `只打灵兽、场上是乌力和克克尔：逃跑（得到 ${a.kind} ${a.label}）`);
  for (const n of ["地灵兽", "水灵兽", "火灵兽", "风灵兽"]) {
    const b = smartChoose(only, ctx([F(0, 100), F(5, 80), E(15, n)]));
    ok(b.kind !== "escape" && b.kind !== "skip", `只打灵兽、场上是${n}：照常打（得到 ${b.kind}）`);
  }
  const c = smartChoose(only, ctx([F(0, 100), F(5, 80), E(15, "乌力"), E(16, "地灵兽")]));
  ok(c.kind !== "escape", `要打的敌人和别的敌人一起出现：照常打（得到 ${c.kind}）`);
  const d = smartChoose({ ...only, onlyFightNames: "地灵兽，水灵兽、火灵兽;风灵兽" }, ctx([F(0, 100), F(5, 80), E(15, "风灵兽")]));
  ok(d.kind !== "escape", `多个名字用逗号、顿号、分号隔开都认（得到 ${d.kind}）`);
  const e = smartChoose(only, { ...ctx([F(0, 100), F(5, 80), E(15, "乌力")]), noEscape: true });
  ok(e.kind !== "escape", `不能逃的战斗（NPC 开的、头目）：没有要打的敌人也照打（得到 ${e.kind}）`);
  const f = smartChoose({ ...only, onlyFightNames: "  " }, ctx([F(0, 100), F(5, 80), E(15, "乌力")]));
  ok(f.kind !== "escape", `留空：不限制（得到 ${f.kind}）`);
  // 倒下的那只不算「场上有」
  const g = smartChoose(only, ctx([F(0, 100), F(5, 80), E(15, "乌力"), { ...E(16, "地灵兽"), hp: 0 }]));
  ok(g.kind === "escape", `要打的敌人已经倒下、只剩别的：逃跑（得到 ${g.kind}）`);
  const h = smartChoose({ ...defaultAi(), escapeNames: "克克尔", escape: false }, ctx([F(0, 100), F(5, 80), E(15, "乌力"), E(16, "克克尔")]));
  ok(h.kind === "escape" && h.label.includes("遇到 克克尔"), `遇到就逃的敌人在场：逃跑（得到 ${h.kind} ${h.label}）`);
  ok(normalizeAi({ ...defaultAi(), onlyFightNames: "灵兽" }).onlyFightNames === "灵兽", "只打的名单存档读得回来");
}
// 「每 N 回」选智能判断也算数：常规是固定行动时，第 N+1、2N+1……回合改由智能判断出手（以前选智能判断等于没设）。
// 用内置方案「日常效率练级」的形状来测：首回合普通攻击、每 3 回合智能判断、常规普通攻击；宠物相同
{
  const A = { kind: "attack" as const, name: "", target: "auto" as const }, AU = { kind: "auto" as const, name: "", target: "auto" as const };
  const guardThen = { kind: "guard" as const, name: "", target: "auto" as const };
  // 常规「防御」、每 3 回合「智能判断」：第 2、3 回合防御，第 4 回合出手，第 5、6 防御，第 7 出手
  const s = { ...defaultAi(), escape: false, first: { ...A }, intervalEvery: 3, interval: { ...AU }, then: guardThen };
  const at = (turn: number, first = false) => smartChoose(s, { ...ctx([F(0, 100), F(5, 80), F(15, 60)]), turn, first });
  ok(at(1, true).kind === "attack", `第 1 回合照首回合：普通攻击（得到 ${at(1, true).kind}）`);
  ok(at(2).kind === "guard" && at(3).kind === "guard", `第 2、3 回合照常规：防御（得到 ${at(2).kind}/${at(3).kind}）`);
  ok(at(4).kind === "attack", `第 4 回合轮到「每 3 回」的智能判断：不防御、自己出手（得到 ${at(4).kind}）`);
  ok(at(5).kind === "guard" && at(7).kind === "attack", `第 5 回合回到常规，第 7 回合再轮到（得到 ${at(5).kind}/${at(7).kind}）`);
  const off = { ...s, intervalEvery: 0 };
  ok(smartChoose(off, { ...ctx([F(0, 100), F(5, 80), F(15, 60)]), turn: 4, first: false }).kind === "guard", "每 N 回关着（0）：一直照常规");
  // 宠物：常规固定「防御」（技能 id 2）、每 3 回合智能判断
  const petD = { ...pet, skills: [...pet.skills, { slot: 1, id: 2, name: "防御", memo: "", field: 0, target: 0, func: "PETSKILL_Guard", option: "" }] };
  const ps = { ...defaultAi(), escape: false, petFirst: { ...A }, petIntervalEvery: 3, petInterval: { ...AU }, petThen: guardThen };
  const pat = (turn: number, first = false) => smartChoose(ps, { ...ctx([F(0, 100), F(5, 80), F(15, 60)]), pet: petD, turn, first }).pet;
  ok(pat(1, true)[0] === 0 && pat(1, true)[1] === 15, `宠物第 1 回合普通攻击（得到 ${pat(1, true).join(",")}）`);
  ok(pat(2)[0] === 1, `宠物第 2 回合照常规防御（得到 ${pat(2).join(",")}）`);
  ok(pat(4)[0] === 0 && pat(4)[1] === 15, `宠物第 4 回合轮到智能判断：出手打敌人（得到 ${pat(4).join(",")}）`);
}
console.log(fail ? `${fail} 项失败` : "全部通过");
if (fail) process.exit(1);
