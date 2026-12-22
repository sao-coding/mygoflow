package mygoflow

import "github.com/egoist/mygo/ui"

// DarkStyle 是預設的深色配色：中性灰的卡片、1px 淡外框、柔和陰影、點陣背景。
func DarkStyle() Style {
	return Style{
		Background: ui.RGB(20, 22, 27), Grid: ui.RGB(52, 56, 68), Edge: ui.RGB(120, 128, 148),
		EdgeSelected: ui.RGB(129, 140, 248), NodeBackground: ui.RGB(30, 33, 41), Header: ui.RGB(70, 90, 140),
		HeaderText: ui.RGB(232, 235, 242), Port: ui.RGB(130, 140, 160), Selection: ui.RGB(129, 140, 248),
		NodeBorder: ui.RGB(62, 68, 84), NodeShadow: ui.RGBA(0, 0, 0, 0.30), MinimapBorder: ui.RGBA(255, 255, 255, 0.12),
		EdgeLabel: ui.RGB(226, 229, 238), EdgeLabelBackground: ui.RGB(36, 40, 50), PortLabel: ui.RGB(170, 177, 192),
		MinimapBackground: ui.RGBA(10, 11, 14, 0.85), MinimapNode: ui.RGB(110, 130, 180), MinimapView: ui.RGB(129, 140, 248),
		HelperLine: ui.RGB(244, 114, 182),
	}
}

// LightStyle 是淺色配色（接近 React Flow 預設：白色卡片、淡灰底、細灰外框）。
// 節點內容的 widget 顏色由你的 ui.Theme 決定，用淺色版時請配 ui.LightTheme()。
func LightStyle() Style {
	return Style{
		Background: ui.RGB(247, 248, 250), Grid: ui.RGB(205, 209, 218), Edge: ui.RGB(140, 148, 166),
		EdgeSelected: ui.RGB(79, 70, 229), NodeBackground: ui.RGB(255, 255, 255), Header: ui.RGB(70, 90, 140),
		HeaderText: ui.RGB(24, 28, 38), Port: ui.RGB(120, 128, 148), Selection: ui.RGB(79, 70, 229),
		NodeBorder: ui.RGB(209, 213, 222), NodeShadow: ui.RGBA(20, 24, 40, 0.10), MinimapBorder: ui.RGBA(0, 0, 0, 0.12),
		EdgeLabel: ui.RGB(40, 44, 56), EdgeLabelBackground: ui.RGB(255, 255, 255), PortLabel: ui.RGB(104, 112, 130),
		MinimapBackground: ui.RGBA(255, 255, 255, 0.9), MinimapNode: ui.RGB(150, 160, 190), MinimapView: ui.RGB(79, 70, 229),
		HelperLine: ui.RGB(219, 39, 119),
	}
}
