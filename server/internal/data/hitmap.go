package data

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// 物件占地（原版客户端 map.cpp readHitMap）：大物件（房子、墙、树丛…）在地图档里只记在锚点那一格，
// 原版客户端照图档的 hit 与 atari（占地格数）把整片范围标成不能走：hit 为 0 时锚点往右 X 格、往上 Y 格都挡住；
// hit 为 2 时那片范围一定可走（桥、门口）。服务端原本只看锚点一格，人就能直直穿过医院、穿过虚空之界的墙。
// 资料 gamedata/map/hitpoints.txt 由 assets/tiles.json（导出的 adrn）产生：图号 占地X 占地Y hit。

type hitPoint struct{ x, y, hit int }

func loadHitPoints(path string) (map[int]hitPoint, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[int]hitPoint{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		c := strings.Fields(line)
		if len(c) < 4 {
			continue
		}
		num, _ := strconv.Atoi(c[0])
		x, _ := strconv.Atoi(c[1])
		y, _ := strconv.Atoi(c[2])
		h, _ := strconv.Atoi(c[3])
		out[num] = hitPoint{x, y, h}
	}
	return out, sc.Err()
}

// buildHitMask 照 readHitMap 的物件那一段算出每格的占地标记：1 挡住、2 一定可走、0 照 mapset。
// 传送点那格永远不挡（门口常常就在房子占地的边上）。
func buildHitMask(f *Floor, hp map[int]hitPoint, warps map[[2]int]Warp) []byte {
	if len(hp) == 0 {
		return nil
	}
	var mask []byte
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			p, ok := hp[int(f.Objs[y*f.W+x])]
			if !ok {
				continue
			}
			if mask == nil {
				mask = make([]byte, f.W*f.H)
			}
			for k := 0; k < p.y; k++ {
				for l := 0; l < p.x; l++ {
					yy, xx := y-k, x+l
					if yy < 0 || xx >= f.W {
						continue
					}
					i := yy*f.W + xx
					switch p.hit {
					case 0:
						if mask[i] != 2 {
							mask[i] = 1
						}
					case 2:
						mask[i] = 2
					}
				}
			}
		}
	}
	if mask != nil {
		for p := range warps {
			if f.In(p[0], p[1]) {
				if i := p[1]*f.W + p[0]; mask[i] == 1 {
					mask[i] = 0
				}
			}
		}
	}
	return mask
}
