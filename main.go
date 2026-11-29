package main

import (
	"fmt"
	"image/color"
	"log"
	"math/rand"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	screenWidth  = 320
	screenHeight = 240
	blockSize    = 8

	gridCols = screenWidth / blockSize
	gridRows = screenHeight / blockSize

	maxPostBeamSpan = 3 // 支えられた支柱から横に伸ばせる限界マス数

	// ホットバー配置定数
	hotbarSlots    = 6
	hotbarSlotSize = 20
	hotbarSlotGap  = 4
	hotbarMarginY  = 4

	// 右上ヘルプボタン配置定数
	infoBtnSize   = 14
	infoBtnMargin = 4

	// 左上AGEバッジ配置定数
	ageBadgeX      = 4
	ageBadgeY      = 4
	ageBadgeHeight = 14
)

const (
	Air       uint8 = 0
	Rock      uint8 = 1 // 基盤岩（崩れない）
	Mud       uint8 = 2 // 泥（経年・条件で崩れる）
	Sand      uint8 = 3 // 砂（崩れやすい）
	Cobble    uint8 = 4 // 脆い石（時間経過で砂に風化）
	ToolPost  uint8 = 9 // 支柱ツール
	ToolErase uint8 = 10 // ブロック・支柱消去ツール
)

type blockInfo struct {
	title string
	lines []string
}

var hotbarOrder = [hotbarSlots]uint8{
	Sand,
	Mud,
	Cobble,
	Rock,
	ToolPost,
	ToolErase,
}

var blockDescriptions = map[uint8]blockInfo{
	Sand: {
		title: "SAND",
		lines: []string{
			"Falls easily.",
			"Slides to side",
			"when blocked.",
		},
	},
	Mud: {
		title: "MUD",
		lines: []string{
			"Span<=2. Ages &",
			"collapses when",
			"unsupported.",
		},
	},
	Cobble: {
		title: "COBBLE",
		lines: []string{
			"Span<=2. Cracks",
			"& weathers into",
			"Sand over time.",
		},
	},
	Rock: {
		title: "ROCK",
		lines: []string{
			"Solid bedrock.",
			"Never falls or",
			"weathers.",
		},
	},
	ToolPost: {
		title: "POST (<=3)",
		lines: []string{
			"Supports blocks.",
			"Beam span <=3",
			"from base post.",
		},
	},
	ToolErase: {
		title: "ERASE",
		lines: []string{
			"Removes block &",
			"post with L-click.",
			"(R-click also works)",
		},
	},
}

type Block struct {
	kind uint8
	age  int
	post bool // 支柱が刺さっているか
}

type Game struct {
	grid         [gridRows][gridCols]Block
	tick         int
	age          int // シミュレーション経過ステップ数
	selectedKind uint8
	showInfo     bool
}

var colors = map[uint8]color.RGBA{
	Air:    {185, 225, 255, 255},
	Rock:   {75, 75, 85, 255},
	Mud:    {125, 68, 28, 255},
	Sand:   {238, 185, 105, 255},
	Cobble: {145, 145, 155, 255},
}

func NewGame() *Game {
	g := &Game{
		selectedKind: ToolPost,
		showInfo:     false,
	}
	rand.Seed(time.Now().UnixNano())

	// 最下段2ブロックを基盤岩にする
	for y := gridRows - 2; y < gridRows; y++ {
		for x := 0; x < gridCols; x++ {
			g.grid[y][x] = Block{kind: Rock}
		}
	}

	// 初期地盤
	for x := 0; x < gridCols; x++ {
		g.grid[gridRows-3][x] = Block{kind: Mud}
	}

	return g
}

func (g *Game) eraseAt(bx, by int) {
	if bx < 0 || bx >= gridCols || by < 0 || by >= gridRows-2 {
		return
	}
	g.grid[by][bx] = Block{kind: Air, age: 0, post: false}
}

func (g *Game) ageBadgeLabel(cx, cy int) string {
	bx := cx / blockSize
	by := cy / blockSize
	if bx >= 0 && bx < gridCols && by >= 0 && by < gridRows {
		b := g.grid[by][bx]
		if b.kind != Air {
			return fmt.Sprintf("AGE:%d (BLK:%d)", g.age, b.age)
		}
	}
	return fmt.Sprintf("AGE:%d", g.age)
}

func (g *Game) ageBadgeBounds(cx, cy int) (x0, y0, width, height int) {
	label := g.ageBadgeLabel(cx, cy)
	x0 = ageBadgeX
	y0 = ageBadgeY
	width = len(label)*6 + 8
	height = ageBadgeHeight
	return x0, y0, width, height
}

func (g *Game) isPointInAgeBadge(cx, cy int) bool {
	x0, y0, width, height := g.ageBadgeBounds(cx, cy)
	return cx >= x0 && cx < x0+width && cy >= y0 && cy < y0+height
}

func infoButtonBounds() (x0, y0, size int) {
	size = infoBtnSize
	x0 = screenWidth - size - infoBtnMargin
	y0 = infoBtnMargin
	return x0, y0, size
}

func isPointInInfoButton(cx, cy int) bool {
	x0, y0, size := infoButtonBounds()
	return cx >= x0 && cx < x0+size && cy >= y0 && cy < y0+size
}

func hotbarBounds() (x0, y0, width, height int) {
	width = hotbarSlots*hotbarSlotSize + (hotbarSlots-1)*hotbarSlotGap
	height = hotbarSlotSize
	x0 = (screenWidth - width) / 2
	y0 = screenHeight - height - hotbarMarginY
	return x0, y0, width, height
}

func (g *Game) hotbarSlotAt(cx, cy int) (int, bool) {
	x0, y0, _, height := hotbarBounds()
	if cy < y0 || cy >= y0+height {
		return -1, false
	}
	for i := 0; i < hotbarSlots; i++ {
		sx := x0 + i*(hotbarSlotSize+hotbarSlotGap)
		if cx >= sx && cx < sx+hotbarSlotSize {
			return i, true
		}
	}
	return -1, false
}

func (g *Game) activeInfoKind(cx, cy int) uint8 {
	if slotIdx, overHotbar := g.hotbarSlotAt(cx, cy); overHotbar && slotIdx >= 0 && slotIdx < len(hotbarOrder) {
		return hotbarOrder[slotIdx]
	}
	return g.selectedKind
}

func (g *Game) Update() error {
	g.tick++

	if inpututil.IsKeyJustPressed(ebiten.KeyDigit1) {
		g.selectedKind = Sand
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDigit2) {
		g.selectedKind = Mud
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDigit3) {
		g.selectedKind = Cobble
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDigit4) {
		g.selectedKind = Rock
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDigit5) {
		g.selectedKind = ToolPost
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDigit6) {
		g.selectedKind = ToolErase
	}

	cx, cy := ebiten.CursorPosition()
	overInfoBtn := isPointInInfoButton(cx, cy)
	overAgeBadge := g.isPointInAgeBadge(cx, cy)
	slotIdx, overHotbar := g.hotbarSlotAt(cx, cy)

	if overInfoBtn {
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			g.showInfo = !g.showInfo
		}
	} else if overHotbar {
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && slotIdx >= 0 && slotIdx < len(hotbarOrder) {
			g.selectedKind = hotbarOrder[slotIdx]
		}
	} else if !overAgeBadge {
		bx := cx / blockSize
		by := cy / blockSize
		if bx >= 0 && bx < gridCols && by >= 0 && by < gridRows {
			// 左クリック：支柱を刺す、ブロックを入れる、または消去ツールで消す
			if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
				cur := g.grid[by][bx]
				switch g.selectedKind {
				case ToolErase:
					g.eraseAt(bx, by)
				case ToolPost:
					if cur.kind != Rock {
						cur.post = true
						g.grid[by][bx] = cur
					}
				default:
					if cur.kind == Air {
						g.grid[by][bx] = Block{
							kind: g.selectedKind,
							age:  0,
							post: cur.post,
						}
					}
				}
			}

			// 右クリック：ブロックや支柱を撤去（基盤岩は除く）
			if ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
				g.eraseAt(bx, by)
			}
		}
	}

	if g.tick%8 == 0 {
		g.stepSimulation()
	}

	return nil
}

// 支柱(x, y)が「下からの支え」または「横つながりの梁（限界距離内）」で支えられているか
func (g *Game) hasPostSupport(x, y int) bool {
	if !g.grid[y][x].post {
		return false
	}

	// 1. 最下段、または真下に固体ブロック・支柱があれば直接支えられている
	if y >= gridRows-1 {
		return true
	}
	below := g.grid[y+1][x]
	if below.kind != Air || below.post {
		return true
	}

	// 2. 左右に連続する支柱をたどり、下から支えられた支柱に限界距離内で繋がっているか確認
	leftSupported := false
	for dist := 1; dist <= maxPostBeamSpan; dist++ {
		lx := x - dist
		if lx < 0 || !g.grid[y][lx].post {
			break
		}
		if g.hasDirectVerticalPostSupport(lx, y) {
			leftSupported = true
			break
		}
	}

	rightSupported := false
	for dist := 1; dist <= maxPostBeamSpan; dist++ {
		rx := x + dist
		if rx >= gridCols || !g.grid[y][rx].post {
			break
		}
		if g.hasDirectVerticalPostSupport(rx, y) {
			rightSupported = true
			break
		}
	}

	return leftSupported || rightSupported
}

// (x, y) の支柱が「直接下方向（地面・固体・下の支柱）」から支えられているか
func (g *Game) hasDirectVerticalPostSupport(x, y int) bool {
	if y >= gridRows-1 {
		return true
	}
	below := g.grid[y+1][x]
	return below.kind != Air || below.post
}

func (g *Game) supportStrength(x, y int) int {
	if y >= gridRows-1 {
		return 99
	}

	b := g.grid[y][x]
	if b.post && g.hasPostSupport(x, y) && b.kind != Air && b.kind != Sand {
		return 20
	}

	below := g.grid[y+1][x]
	if below.kind != Air {
		if below.kind == Rock {
			return 99
		}
		if below.post {
			return 15
		}
		return 10
	}

	leftReach := 0
	for lx := x - 1; lx >= 0; lx-- {
		neighbor := g.grid[y][lx]
		if neighbor.kind == Air {
			break
		}
		leftReach++
		if neighbor.post || (y+1 < gridRows && g.grid[y+1][lx].kind != Air) {
			break
		}
	}

	rightReach := 0
	for rx := x + 1; rx < gridCols; rx++ {
		neighbor := g.grid[y][rx]
		if neighbor.kind == Air {
			break
		}
		rightReach++
		if neighbor.post || (y+1 < gridRows && g.grid[y+1][rx].kind != Air) {
			break
		}
	}

	if leftReach > 0 && rightReach > 0 {
		return minInt(leftReach, rightReach) + 1
	}
	return maxInt(leftReach, rightReach)
}

func maxHorizontalSpan(kind uint8) int {
	switch kind {
	case Cobble:
		return 2
	case Mud:
		return 2
	case Sand:
		return 0
	default:
		return 99
	}
}

func (g *Game) crackLevel(x, y int) int {
	b := g.grid[y][x]
	if b.kind == Air || b.kind == Rock || b.kind == Sand {
		return 0
	}

	level := 0

	if b.kind == Cobble {
		if b.age >= 50 {
			level = maxInt(level, 2)
		} else if b.age >= 32 {
			level = maxInt(level, 1)
		}
	}

	if y+1 < gridRows && g.grid[y+1][x].kind == Air {
		strength := g.supportStrength(x, y)
		limit := maxHorizontalSpan(b.kind)

		if strength <= limit {
			level = maxInt(level, 2)
		} else if strength == limit+1 {
			level = maxInt(level, 1)
		}
	}

	if b.kind == Mud && b.age >= 12 {
		level = maxInt(level, 1)
	}

	return level
}

func (g *Game) stepSimulation() {
	g.age++

	for y := gridRows - 2; y >= 0; y-- {
		for x := 0; x < gridCols; x++ {
			b := g.grid[y][x]

			// 1. 支柱自体の落下処理：下からも横梁からも支えられていなければ落下
			if b.post && !g.hasPostSupport(x, y) {
				below := g.grid[y+1][x]
				if below.kind == Air && !below.post {
					if b.kind != Air {
						b.age++
						if b.kind == Cobble && b.age > 60 {
							b.kind = Sand
							b.age = 0
						}
					}
					g.grid[y+1][x] = b
					g.grid[y][x] = Block{}
					continue
				}
			}

			if b.kind == Air || b.kind == Rock {
				g.grid[y][x] = b
				continue
			}

			// 2. ブロックの経年劣化（age）進行
			b.age++
			if b.kind == Cobble && b.age > 60 {
				b.kind = Sand
				b.age = 0
			}

			// 3. ブロック単体の崩落・滑り判定
			strength := g.supportStrength(x, y)
			limit := maxHorizontalSpan(b.kind)

			hasPostAnchor := b.post && g.hasPostSupport(x, y) && b.kind != Sand
			overhungTooFar := !hasPostAnchor && strength <= limit && g.grid[y+1][x].kind == Air
			shouldCollapse := (!hasPostAnchor && b.kind == Sand) ||
				overhungTooFar ||
				(!hasPostAnchor && b.kind == Mud && b.age > 16 && strength <= 1)

			if shouldCollapse {
				keepPost := b.post
				movingBlock := Block{kind: b.kind, age: b.age, post: false}

				if g.grid[y+1][x].kind == Air {
					dst := g.grid[y+1][x]
					dst.kind = movingBlock.kind
					dst.age = movingBlock.age
					g.grid[y+1][x] = dst
					g.grid[y][x] = Block{kind: Air, age: 0, post: keepPost}
					continue
				}

				leftEmpty := x > 0 && g.grid[y+1][x-1].kind == Air
				rightEmpty := x < gridCols-1 && g.grid[y+1][x+1].kind == Air

				moved := false
				if leftEmpty && rightEmpty {
					targetX := x - 1
					if rand.Float32() < 0.5 {
						targetX = x + 1
					}
					dst := g.grid[y+1][targetX]
					dst.kind = movingBlock.kind
					dst.age = movingBlock.age
					g.grid[y+1][targetX] = dst
					moved = true
				} else if leftEmpty {
					dst := g.grid[y+1][x-1]
					dst.kind = movingBlock.kind
					dst.age = movingBlock.age
					g.grid[y+1][x-1] = dst
					moved = true
				} else if rightEmpty {
					dst := g.grid[y+1][x+1]
					dst.kind = movingBlock.kind
					dst.age = movingBlock.age
					g.grid[y+1][x+1] = dst
					moved = true
				}

				if moved {
					g.grid[y][x] = Block{kind: Air, age: 0, post: keepPost}
				} else {
					g.grid[y][x] = b
				}
			} else {
				g.grid[y][x] = b
			}
		}
	}
}

func drawCrack(screen *ebiten.Image, px, py float64, level int) {
	if level <= 0 {
		return
	}

	crackCol := color.RGBA{45, 35, 30, 220}
	if level >= 2 {
		crackCol = color.RGBA{30, 15, 15, 255}
	}

	ebitenutil.DrawLine(screen, px+2, py+1, px+4, py+4, crackCol)
	ebitenutil.DrawLine(screen, px+4, py+4, px+3, py+7, crackCol)

	if level >= 2 {
		ebitenutil.DrawLine(screen, px+4, py+4, px+6, py+3, crackCol)
		ebitenutil.DrawLine(screen, px+6, py+3, px+7, py+6, crackCol)
		ebitenutil.DrawLine(screen, px+2, py+1, px+1, py+3, crackCol)
	}
}

func drawPostMark(screen *ebiten.Image, px, py float64, hasBlock bool) {
	postCol := color.RGBA{60, 42, 26, 220}
	if !hasBlock {
		ebitenutil.DrawRect(screen, px+1, py+1, blockSize-2, 1, postCol)
		ebitenutil.DrawRect(screen, px+1, py+blockSize-2, blockSize-2, 1, postCol)
		ebitenutil.DrawRect(screen, px+1, py+1, 1, blockSize-2, postCol)
		ebitenutil.DrawRect(screen, px+blockSize-2, py+1, 1, blockSize-2, postCol)
		ebitenutil.DrawLine(screen, px+2, py+2, px+blockSize-3, py+blockSize-3, postCol)
	} else {
		ebitenutil.DrawRect(screen, px+1, py+1, 2, 2, postCol)
		ebitenutil.DrawRect(screen, px+blockSize-3, py+1, 2, 2, postCol)
		ebitenutil.DrawRect(screen, px+1, py+blockSize-3, 2, 2, postCol)
		ebitenutil.DrawRect(screen, px+blockSize-3, py+blockSize-3, 2, 2, postCol)
	}
}

func (g *Game) drawAgeBadge(screen *ebiten.Image, cx, cy int) {
	x0, y0, width, height := g.ageBadgeBounds(cx, cy)
	label := g.ageBadgeLabel(cx, cy)

	ebitenutil.DrawRect(screen, float64(x0), float64(y0), float64(width), float64(height), color.RGBA{25, 28, 34, 215})
	ebitenutil.DrawRect(screen, float64(x0), float64(y0), float64(width), 1, color.RGBA{120, 130, 150, 215})
	ebitenutil.DrawRect(screen, float64(x0), float64(y0+height-1), float64(width), 1, color.RGBA{120, 130, 150, 215})
	ebitenutil.DrawRect(screen, float64(x0), float64(y0), 1, float64(height), color.RGBA{120, 130, 150, 215})
	ebitenutil.DrawRect(screen, float64(x0+width-1), float64(y0), 1, float64(height), color.RGBA{120, 130, 150, 215})
	ebitenutil.DebugPrintAt(screen, label, x0+4, y0+1)
}

func (g *Game) drawHotbar(screen *ebiten.Image, cx, cy int) {
	x0, y0, width, height := hotbarBounds()

	// ホットバー全体の背景パネル
	ebitenutil.DrawRect(screen, float64(x0-2), float64(y0-2), float64(width+4), float64(height+4), color.RGBA{25, 25, 30, 210})

	for i, kind := range hotbarOrder {
		sx := float64(x0 + i*(hotbarSlotSize+hotbarSlotGap))
		sy := float64(y0)
		sz := float64(hotbarSlotSize)
		isSelected := g.selectedKind == kind
		isHovered := cx >= int(sx) && cx < int(sx+sz) && cy >= int(sy) && cy < int(sy+sz)

		bgCol := color.RGBA{55, 55, 62, 235}
		if isHovered {
			bgCol = color.RGBA{75, 75, 85, 245}
		}
		ebitenutil.DrawRect(screen, sx, sy, sz, sz, bgCol)

		// スロット内のブロック/ツールアイコン
		iconSize := 10.0
		ix := sx + (sz-iconSize)/2
		iy := sy + (sz-iconSize)/2 + 1
		switch kind {
		case ToolPost:
			postIconCol := color.RGBA{185, 130, 75, 255}
			ebitenutil.DrawRect(screen, ix, iy, iconSize, 1, postIconCol)
			ebitenutil.DrawRect(screen, ix, iy+iconSize-1, iconSize, 1, postIconCol)
			ebitenutil.DrawRect(screen, ix, iy, 1, iconSize, postIconCol)
			ebitenutil.DrawRect(screen, ix+iconSize-1, iy, 1, iconSize, postIconCol)
			ebitenutil.DrawLine(screen, ix+1, iy+1, ix+iconSize-2, iy+iconSize-2, postIconCol)
		case ToolErase:
			eraseCol := color.RGBA{235, 95, 95, 255}
			ebitenutil.DrawLine(screen, ix+1, iy+1, ix+iconSize-1, iy+iconSize-1, eraseCol)
			ebitenutil.DrawLine(screen, ix+iconSize-1, iy+1, ix+1, iy+iconSize-1, eraseCol)
		default:
			col := colors[kind]
			ebitenutil.DrawRect(screen, ix, iy, iconSize, iconSize, col)
			border := color.RGBA{
				R: uint8(maxInt(0, int(col.R)-30)),
				G: uint8(maxInt(0, int(col.G)-30)),
				B: uint8(maxInt(0, int(col.B)-30)),
				A: 255,
			}
			ebitenutil.DrawRect(screen, ix, iy, iconSize, 1, border)
			ebitenutil.DrawRect(screen, ix, iy, 1, iconSize, border)
		}

		// スロット番号（1〜6）
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%d", i+1), int(sx)+2, int(sy)+1)

		// 選択中スロットの外枠強調
		if isSelected {
			selCol := color.RGBA{255, 240, 120, 255}
			ebitenutil.DrawRect(screen, sx-1, sy-1, sz+2, 2, selCol)
			ebitenutil.DrawRect(screen, sx-1, sy+sz-1, sz+2, 2, selCol)
			ebitenutil.DrawRect(screen, sx-1, sy-1, 2, sz+2, selCol)
			ebitenutil.DrawRect(screen, sx+sz-1, sy-1, 2, sz+2, selCol)
		}
	}
}

func (g *Game) drawInfoUI(screen *ebiten.Image, cx, cy int) {
	bx, by, size := infoButtonBounds()
	isHovered := isPointInInfoButton(cx, cy)

	btnBg := color.RGBA{35, 35, 42, 220}
	if g.showInfo {
		btnBg = color.RGBA{75, 70, 35, 235}
	} else if isHovered {
		btnBg = color.RGBA{55, 55, 65, 235}
	}
	ebitenutil.DrawRect(screen, float64(bx), float64(by), float64(size), float64(size), btnBg)

	borderCol := color.RGBA{200, 200, 210, 230}
	if g.showInfo {
		borderCol = color.RGBA{255, 240, 120, 255}
	}
	ebitenutil.DrawRect(screen, float64(bx), float64(by), float64(size), 1, borderCol)
	ebitenutil.DrawRect(screen, float64(bx), float64(by+size-1), float64(size), 1, borderCol)
	ebitenutil.DrawRect(screen, float64(bx), float64(by), 1, float64(size), borderCol)
	ebitenutil.DrawRect(screen, float64(bx+size-1), float64(by), 1, float64(size), borderCol)
	ebitenutil.DebugPrintAt(screen, "?", bx+4, by+1)

	if !g.showInfo {
		return
	}

	targetKind := g.activeInfoKind(cx, cy)
	info, ok := blockDescriptions[targetKind]
	if !ok {
		return
	}

	panelW := 112.0
	panelH := 56.0
	px := float64(screenWidth) - panelW - float64(infoBtnMargin)
	py := float64(by + size + 3)

	ebitenutil.DrawRect(screen, px, py, panelW, panelH, color.RGBA{20, 22, 28, 225})
	ebitenutil.DrawRect(screen, px, py, panelW, 1, color.RGBA{120, 130, 150, 220})
	ebitenutil.DrawRect(screen, px, py+panelH-1, panelW, 1, color.RGBA{120, 130, 150, 220})
	ebitenutil.DrawRect(screen, px, py, 1, panelH, color.RGBA{120, 130, 150, 220})
	ebitenutil.DrawRect(screen, px+panelW-1, py, 1, panelH, color.RGBA{120, 130, 150, 220})

	ebitenutil.DebugPrintAt(screen, info.title, int(px)+5, int(py)+3)
	for i, line := range info.lines {
		ebitenutil.DebugPrintAt(screen, line, int(px)+5, int(py)+15+i*10)
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	for y := 0; y < gridRows; y++ {
		for x := 0; x < gridCols; x++ {
			b := g.grid[y][x]
			col := colors[b.kind]

			px := float64(x * blockSize)
			py := float64(y * blockSize)
			ebitenutil.DrawRect(screen, px, py, blockSize, blockSize, col)

			if b.kind != Air {
				border := color.RGBA{
					R: uint8(maxInt(0, int(col.R)-25)),
					G: uint8(maxInt(0, int(col.G)-25)),
					B: uint8(maxInt(0, int(col.B)-25)),
					A: 255,
				}
				ebitenutil.DrawRect(screen, px, py, blockSize, 1, border)
				ebitenutil.DrawRect(screen, px, py, 1, blockSize, border)

				level := g.crackLevel(x, y)
				drawCrack(screen, px, py, level)
			}

			if b.post {
				drawPostMark(screen, px, py, b.kind != Air)
			}
		}
	}

	cx, cy := ebiten.CursorPosition()
	_, overHotbar := g.hotbarSlotAt(cx, cy)
	overInfoBtn := isPointInInfoButton(cx, cy)
	overAgeBadge := g.isPointInAgeBadge(cx, cy)
	if !overHotbar && !overInfoBtn && !overAgeBadge {
		bx := cx / blockSize
		by := cy / blockSize
		if bx >= 0 && bx < gridCols && by >= 0 && by < gridRows {
			px := float64(bx * blockSize)
			py := float64(by * blockSize)
			cursorCol := color.RGBA{255, 255, 255, 220}
			if g.selectedKind == ToolErase {
				cursorCol = color.RGBA{255, 110, 110, 235}
			}
			ebitenutil.DrawRect(screen, px, py, blockSize, 1, cursorCol)
			ebitenutil.DrawRect(screen, px, py+blockSize-1, blockSize, 1, cursorCol)
			ebitenutil.DrawRect(screen, px, py, 1, blockSize, cursorCol)
			ebitenutil.DrawRect(screen, px+blockSize-1, py, 1, blockSize, cursorCol)
		}
	}

	g.drawAgeBadge(screen, cx, cy)
	g.drawHotbar(screen, cx, cy)
	g.drawInfoUI(screen, cx, cy)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*2, screenHeight*2)
	ebiten.SetWindowTitle("梁対応＆経年劣化対応 ブロックシミュレータ")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}