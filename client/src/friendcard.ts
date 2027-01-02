// 原版「交換名片」：獨立於組隊與家族，名片資料由伺服器持久化。
import type { FriendCardEntry } from "./proto.gen.ts";
import { FONT, type Ui } from "./ui.ts";

export interface FriendCardHost {
  ui: Ui;
  send(cmd: string, target?: number): void;
  chat(text: string): void;
  confirm(text: string, done: (yes: boolean) => void): void;
}

export class FriendCardWindow {
  open = false;
  friends: FriendCardEntry[] = [];
  incoming: FriendCardEntry[] = [];
  target = -1;
  private incomingPage = 0;
  private friendsPage = 0;
  private host: FriendCardHost;

  constructor(host: FriendCardHost) { this.host = host; }
  show() { this.open = true; this.host.send("list"); }
  close() { this.open = false; }
  toggle() { if (this.open) this.close(); else this.show(); }
  setList(friends: FriendCardEntry[], incoming: FriendCardEntry[]) {
    this.friends = friends ?? []; this.incoming = incoming ?? [];
    this.incomingPage = Math.min(this.incomingPage, Math.max(0, Math.ceil(this.incoming.length / 3) - 1));
    this.friendsPage = Math.min(this.friendsPage, Math.max(0, Math.ceil(this.friends.length / 3) - 1));
  }
  frame(rects: [number, number, number, number][]) {
    if (!this.open) return;
    const ui = this.host.ui, x = 190, y = 100, w = 420, h = 420;
    ui.hitBox(x, y, x + w, y + h, "friend-card-window", false);
    ui.box(x, y, x + w, y + h, "#25212b", true);
    ui.box(x + 2, y + 2, x + w - 2, y + h - 2, "#b7a6c8", false);
    rects.push([x, y, x + w, y + h]);
    ui.text(x + 18, y + 14, "交換名片／名片簿", FONT.YELLOW);
    if (ui.textButton(x + 270, y + 14, "[重新整理]", FONT.WHITE, "friend-refresh")) this.host.send("list");
    if (ui.textButton(x + w - 52, y + 14, "[關閉]", FONT.WHITE, "friend-close")) this.close();

    ui.text(x + 18, y + 48, "目前指向的玩家：", FONT.WHITE);
    const canRequest = this.target > 0;
    ui.text(x + 150, y + 48, canRequest ? `已選取玩家 #${this.target}` : "請將游標移到地圖上的玩家", canRequest ? FONT.AQUA : FONT.GRAY);
    if (ui.textButton(x + 18, y + 72, "[向此玩家提出交換名片]", canRequest ? FONT.YELLOW : FONT.GRAY, "friend-request") && canRequest) {
      this.host.send("request", this.target);
    }

    ui.text(x + 18, y + 112, "待處理的交換申請", FONT.YELLOW);
    if (!this.incoming.length) ui.text(x + 28, y + 140, "目前沒有申請", FONT.GRAY);
    this.incoming.slice(this.incomingPage * 3, this.incomingPage * 3 + 3).forEach((p, i) => {
      const yy = y + 140 + i * 28;
      ui.text(x + 28, yy, p.name, FONT.WHITE);
      ui.text(x + 238, yy, p.online ? "在線" : "離線", p.online ? FONT.GREEN : FONT.GRAY);
      if (ui.textButton(x + 292, yy, "[接受]", FONT.AQUA, `friend-accept-${p.id}`)) this.host.send("accept", p.id);
      if (ui.textButton(x + 350, yy, "[拒絕]", FONT.RED, `friend-reject-${p.id}`)) this.host.send("reject", p.id);
    });

    if (this.incoming.length > 3) {
      ui.text(x + 18, y + 226, `${this.incomingPage + 1} / ${Math.ceil(this.incoming.length / 3)}`, FONT.GRAY);
      if (ui.textButton(x + 238, y + 222, "[上一頁]", this.incomingPage > 0 ? FONT.WHITE : FONT.GRAY, "friend-in-prev") && this.incomingPage > 0) this.incomingPage--;
      if (ui.textButton(x + 320, y + 222, "[下一頁]", this.incomingPage < Math.ceil(this.incoming.length / 3) - 1 ? FONT.WHITE : FONT.GRAY, "friend-in-next") && this.incomingPage < Math.ceil(this.incoming.length / 3) - 1) this.incomingPage++;
    }

    const fy = y + 292;
    ui.text(x + 18, fy, "我的名片", FONT.YELLOW);
    if (!this.friends.length) ui.text(x + 28, fy + 28, "尚未交換名片", FONT.GRAY);
    if (this.friends.length > 3) {
      ui.text(x + 18, y + h - 34, `${this.friendsPage + 1} / ${Math.ceil(this.friends.length / 3)}`, FONT.GRAY);
      if (ui.textButton(x + 238, y + h - 38, "[上一頁]", this.friendsPage > 0 ? FONT.WHITE : FONT.GRAY, "friend-list-prev") && this.friendsPage > 0) this.friendsPage--;
      if (ui.textButton(x + 320, y + h - 38, "[下一頁]", this.friendsPage < Math.ceil(this.friends.length / 3) - 1 ? FONT.WHITE : FONT.GRAY, "friend-list-next") && this.friendsPage < Math.ceil(this.friends.length / 3) - 1) this.friendsPage++;
    }
    this.friends.slice(this.friendsPage * 3, this.friendsPage * 3 + 3).forEach((p, i) => {
      const yy = fy + 28 + i * 24;
      ui.text(x + 28, yy, p.name, FONT.WHITE);
      ui.text(x + 238, yy, p.online ? "在線" : "離線", p.online ? FONT.GREEN : FONT.GRAY);
      if (ui.textButton(x + 330, yy, "[刪除]", FONT.RED, `friend-remove-${p.id}`)) {
        this.host.confirm(`確定刪除與 ${p.name} 的名片嗎？`, (yes) => { if (yes) this.host.send("remove", p.id); });
      }
    });

  }
}
