package mygoflow

import "math"

// ---- 上下左右四邊的共用幾何 ----

// sideVec 回傳某一邊向外的單位法向量。
func sideVec(s PortSide) (float32, float32) {
	switch s {
	case SideLeft:
		return -1, 0
	case SideTop:
		return 0, -1
	case SideBottom:
		return 0, 1
	}
	return 1, 0
}

func verticalSide(s PortSide) bool { return s == SideTop || s == SideBottom }

// sideSlot 回傳左右緣排版時，ports[i] 是第幾個、共有幾個：固定在上下緣的埠不佔位置。
func sideSlot(ports []Port, i int) (k, cnt int) {
	for j, p := range ports {
		if verticalSide(p.Side) {
			continue
		}
		if j < i {
			k++
		}
		cnt++
	}
	return
}

// edgeSlot 回傳上/下緣排版時，該埠是第幾個、共有幾個：同一邊的輸入埠（在前）與輸出埠一起沿寬度等距排列。
// SideAll 埠在每一邊都佔一個位置，因此換邊不會讓其他埠移動。
func edgeSlot(n *Node, out bool, i int, side PortSide) (k, cnt int) {
	for _, o := range []bool{false, true} {
		for j, p := range portList(n, o) {
			if p.Side != side && p.Side != SideAll {
				continue
			}
			if o == out && j == i {
				k = cnt
			}
			cnt++
		}
	}
	return
}

// horizontalPorts 回傳列式排版中佔列的埠索引（固定在上下緣的埠除外）。
func horizontalPorts(ports []Port) []int {
	var res []int
	for i, p := range ports {
		if !verticalSide(p.Side) {
			res = append(res, i)
		}
	}
	return res
}

// hasVerticalPorts 回報節點是否有可能把圓點畫在上下緣的埠。
func hasVerticalPorts(n *Node) bool {
	for _, ports := range [][]Port{n.Inputs, n.Outputs} {
		for _, p := range ports {
			if !p.Hidden && (verticalSide(p.Side) || p.Side == SideAll) {
				return true
			}
		}
	}
	return false
}

// nodeRect 回傳節點的外框 {x0, y0, x1, y1}（圖座標）。
func (e *Editor) nodeRect(n *Node) [4]float32 {
	w, h := e.NodeSize(n)
	x, y := e.abs(n)
	return [4]float32{x, y, x + w, y + h}
}

// autoSide 是 SideAll 的選邊：from 是埠所在節點、to 是另一端（節點外框或游標點）。
// 先比較兩軸的「間隙」（中心距離扣掉兩者半寬/半高）決定水平或垂直，再依方向選邊；
// 有上一次的選擇時（had），換軸或換方向都要超過 hys 才動作（遲滯）。
func autoSide(from, to [4]float32, prev PortSide, had bool, hys float32) PortSide {
	dx := (to[0]+to[2])/2 - (from[0]+from[2])/2
	dy := (to[1]+to[3])/2 - (from[1]+from[3])/2
	gx := float32(math.Abs(float64(dx))) - (from[2]-from[0]+to[2]-to[0])/2
	gy := float32(math.Abs(float64(dy))) - (from[3]-from[1]+to[3]-to[1])/2
	vertical := gy > gx
	if had {
		vertical = verticalSide(prev)
		switch {
		case vertical && gx > gy+hys:
			vertical = false
		case !vertical && gy > gx+hys:
			vertical = true
		}
	}
	d, neg, pos := dx, SideLeft, SideRight
	if vertical {
		d, neg, pos = dy, SideTop, SideBottom
	}
	switch {
	case d > hys:
		return pos
	case d < -hys:
		return neg
	case had && (prev == neg || prev == pos):
		return prev
	case d < 0:
		return neg
	}
	return pos
}
