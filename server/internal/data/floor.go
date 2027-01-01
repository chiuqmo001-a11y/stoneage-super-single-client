// Package data 读取原版服务端数据（h5/gamedata，复制自 serv/bin/gmsv/data 的 map/ 与 npc/），格式语义见 h5/CLAUDE.md 的"架构 → 数据来源与语义"。
package data

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Floor 是一张地图（楼层）。坐标 (x, y) 的下标为 y*W + x。
type Floor struct {
	ID         int
	Name       string
	Palette    int // 显示名第二段；-1 表示按时间自动切换（原客户端 palNo = -1）
	W, H       int
	Tiles      []uint16 // 地块的地图图号
	Objs       []uint16 // 物件的地图图号，0 为无
	DefaultBGM int      // 本楼层原版地图主背景音乐记号（40..55）；用于直达/洞窟中段视野内无记号时自动播放对应洞窟/村庄音乐
	Path       string
	Hit        []byte // 物件占地标记（hitmap.go）：1 挡住、2 一定可走、0 照 mapset；nil 表示这层没有大物件
}

func (f *Floor) In(x, y int) bool { return x >= 0 && y >= 0 && x < f.W && y < f.H }

var mapMagic = []byte("LS2MAP")

// ParseFloor 解析一个 LS2MAP 文件（gmsv/map/readmap.c MAP_readMapOne）：
// 魔数[6] + 楼层号 BE u16 + 显示名[32]（GBK，"名字|调色板"）+ 宽、高 BE u16 + 地块[宽×高] BE u16 + 物件[宽×高] BE u16。
func ParseFloor(b []byte) (*Floor, error) {
	if len(b) < 6+2+32+4 || !bytes.Equal(b[:6], mapMagic) {
		return nil, fmt.Errorf("不是 LS2MAP 文件")
	}
	f := &Floor{ID: int(binary.BigEndian.Uint16(b[6:]))}
	show := b[8:40]
	if i := bytes.IndexByte(show, 0); i >= 0 {
		show = show[:i]
	}
	name, pal, _ := strings.Cut(GBK(show), "|")
	f.Name = name
	f.Palette = -1
	if p, err := strconv.Atoi(strings.TrimSpace(pal)); err == nil {
		f.Palette = p
	}
	// 玛丽娜丝渔村(2000)与萨村(1000)/加加(3000)/卡村(4000)同属露天主城，统一跟随游戏内日出/白天/傍晚/夜晚昼夜循环
	if f.ID == 2000 && f.Palette == 0 {
		f.Palette = -1
	}
	f.W = int(binary.BigEndian.Uint16(b[40:]))
	f.H = int(binary.BigEndian.Uint16(b[42:]))
	n := f.W * f.H
	if len(b) < 44+n*4 {
		return nil, fmt.Errorf("楼层 %d：数据长度 %d 小于 %dx%d 所需", f.ID, len(b), f.W, f.H)
	}
	f.Tiles = make([]uint16, n)
	f.Objs = make([]uint16, n)
	var bgmCounts [56]int
	for i := 0; i < n; i++ {
		t := binary.BigEndian.Uint16(b[44+i*2:])
		o := binary.BigEndian.Uint16(b[44+n*2+i*2:])
		f.Tiles[i] = t
		f.Objs[i] = o
		if t >= 40 && t <= 55 {
			bgmCounts[t]++
		}
		if o >= 40 && o <= 55 {
			bgmCounts[o]++
		}
	}
	bestMk, bestCnt := 0, 0
	for mk := 40; mk <= 55; mk++ {
		if bgmCounts[mk] > bestCnt {
			bestMk, bestCnt = mk, bgmCounts[mk]
		}
	}
	if bestMk == 0 {
		// 部分原版洞窟深层（如 60054 帕拉火之眼）或室内商店（如 2009 渔村24H大厅）自身不放记号，原客户端靠继承上一层音乐；
		// 传送直达时按楼层类型兜底为对应原版音乐记号（43=sabgm_d1 洞窟、40=sabgm_t0 室内城镇、45=sabgm_f0 野外）。
		switch {
		case (f.ID >= 10000 && f.ID < 40000) || (f.ID >= 5500 && f.ID < 5600) || (f.ID >= 60000 && f.ID < 61000) || (f.ID >= 8000 && f.ID < 9000) || (f.ID >= 40 && f.ID <= 50):
			bestMk = 43
		case f.ID == 2009 || (f.ID >= 1000 && f.ID < 8000 && f.ID%100 != 0):
			bestMk = 40
		case f.ID == 100 || f.ID == 200 || f.ID == 300 || f.ID == 400 || f.ID == 500 || (f.ID >= 700 && f.ID <= 709):
			bestMk = 45
		}
	}
	f.DefaultBGM = bestMk
	return f, nil
}

// LoadFloors 递归读取 dir 下所有 LS2MAP 文件（MAP_readMapDir）。同一楼层号出现多次时，按路径排序后靠后的覆盖靠前的。
func LoadFloors(dir string) (map[int]*Floor, []string, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(paths)
	floors := map[int]*Floor{}
	var warnings []string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil || !bytes.HasPrefix(b, mapMagic) {
			continue
		}
		f, err := ParseFloor(b)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		f.Path = p
		if old, ok := floors[f.ID]; ok {
			warnings = append(warnings, fmt.Sprintf("楼层 %d 重复：%s 覆盖 %s", f.ID, p, old.Path))
		}
		floors[f.ID] = f
	}
	return floors, warnings, nil
}

// DecodeText 同时读取原版 GBK 与新增 UTF-8 资料。先检查 UTF-8，避免把伊甸园 add80 的 UTF-8 NPC 名称与对话误当 GBK 解码。
func GBK(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	s, err := simplifiedchinese.GBK.NewDecoder().Bytes(b)
	if err != nil {
		return string(bytes.ToValidUTF8(b, []byte("?")))
	}
	return string(s)
}
