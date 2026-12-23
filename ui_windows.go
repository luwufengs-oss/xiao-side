package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// A small native window. Window state belongs to the message-loop thread;
// only the read-only snapshot query runs in the background.
var (
	sideUser    = syscall.NewLazyDLL("user32.dll")
	sideGDI     = syscall.NewLazyDLL("gdi32.dll")
	sideKernel  = syscall.NewLazyDLL("kernel32.dll")
	sideProcs   = map[string]*syscall.LazyProc{}
	sideFilters = [...]string{"全部", "Codex", "WorkBuddy"}
)

// Pointer arguments must stay valid across stack growth and Win32 callbacks.
//
//go:uintptrescapes
func sideCall(dll *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	p := sideProcs[name]
	if p == nil {
		p = dll.NewProc(name)
		sideProcs[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}

func sideString(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", " "))
	return p
}

type sideRect struct{ left, top, right, bottom int32 }
type sideClass struct {
	style                            uint32
	proc                             uintptr
	extraClass, extraWindow          int32
	module, icon, cursor, background uintptr
	menu, name                       *uint16
}

type sideWindow struct {
	hwnd                          uintptr
	dpi, width, height            int
	filter, offset, cursor, wheel int
	ready, busy                   bool
	snapshot                      Snapshot
	tasks                         []Task
	results                       chan Snapshot
}

const (
	sideLoaded = 0x8001
	sideRow    = 64
	sideFooter = 32
	sideInk    = 0x17243b
	sideMuted  = 0x586981
	sideAccent = 0x2463da
)

func (w *sideWindow) px(v int) int { return (v*w.dpi + 48) / 96 }
func (w *sideWindow) refresh() {
	if w.busy {
		return
	}
	w.busy = true
	go func(hwnd uintptr, out chan<- Snapshot) {
		out <- loadSnapshot()
		sideUser.NewProc("PostMessageW").Call(hwnd, sideLoaded, 0, 0)
	}(w.hwnd, w.results)
}
func (w *sideWindow) redraw() {
	sideCall(sideUser, "InvalidateRect", w.hwnd, 0, 0)
}
func (w *sideWindow) update() {
	var selected Task
	if w.cursor >= 0 && w.cursor < len(w.tasks) {
		selected = w.tasks[w.cursor]
	}
	w.tasks = nil
	for _, t := range w.snapshot.Tasks {
		if w.filter == 0 || t.Source == sideFilters[w.filter] {
			w.tasks = append(w.tasks, t)
		}
	}
	w.offset = min(w.offset, max(0, len(w.tasks)-w.page()))
	w.cursor = -1
	for i := w.offset; i < len(w.tasks) && i < w.offset+w.page(); i++ {
		t := w.tasks[i]
		if selected.ID != "" && selected.ID == t.ID && selected.Source == t.Source {
			w.cursor = i
			break
		}
	}
	w.redraw()
}

func (w *sideWindow) top() int {
	if w.snapshot.Warning != "" {
		return 140
	}
	return 58
}
func (w *sideWindow) page() int {
	return max(1, (w.height-w.top()-sideFooter)/sideRow)
}
func (w *sideWindow) scroll(n int) {
	w.offset = max(0, min(w.offset+n, len(w.tasks)-w.page()))
	w.cursor = -1
	w.redraw()
}
func (w *sideWindow) open(i int) {
	if i < 0 || i >= len(w.tasks) {
		return
	}
	if msg := activate(w.tasks[i]); msg != "" {
		sideAlert(w.hwnd, msg)
	}
}
func sideAlert(hwnd uintptr, msg string) {
	sideUser.NewProc("MessageBoxW").Call(hwnd, uintptr(unsafe.Pointer(sideString(msg))), uintptr(unsafe.Pointer(sideString("小Side"))), 0x40)
}

func (w *sideWindow) click(x, y int) {
	if y >= 11 && y < 47 && x >= 12 && x < w.width-12 {
		w.filter = (x - 12) * 3 / (w.width - 24)
		w.offset = 0
		w.update()
	} else if y >= w.top() && y < w.top()+w.page()*sideRow && y < w.height-sideFooter {
		w.open(w.offset + (y-w.top())/sideRow)
	} else if y >= w.height-sideFooter && x > w.width-86 {
		if x < w.width-46 {
			w.scroll(-w.page())
		} else {
			w.scroll(w.page())
		}
	}
}

func (w *sideWindow) key(k uintptr) bool {
	switch k {
	case 9: // Tab switches source.
		w.filter = (w.filter + 1) % len(sideFilters)
		w.offset = 0
		w.update()
		return true
	case 13:
		w.open(w.cursor)
		return true
	case 0x26, 0x28:
		if w.cursor < 0 {
			w.cursor = w.offset
		} else if k == 0x26 {
			w.cursor--
		} else {
			w.cursor++
		}
	case 0x21:
		w.scroll(-w.page())
		return true
	case 0x22:
		w.scroll(w.page())
		return true
	case 0x24:
		w.cursor = 0
	case 0x23:
		w.cursor = len(w.tasks) - 1
	default:
		return false
	}
	if len(w.tasks) == 0 {
		w.cursor = -1
		return true
	}
	w.cursor = max(0, min(w.cursor, len(w.tasks)-1))
	w.offset = max(w.cursor-w.page()+1, min(w.cursor, w.offset))
	w.redraw()
	return true
}

func (w *sideWindow) proc(hwnd, msg, a, b uintptr) uintptr {
	switch msg {
	case 2: // WM_DESTROY
		sideCall(sideUser, "PostQuitMessage", 0)
	case 5: // WM_SIZE
		if a != 1 {
			w.width = (int(b&0xffff)*96 + w.dpi/2) / w.dpi
			w.height = (int((b>>16)&0xffff)*96 + w.dpi/2) / w.dpi
			w.offset = min(w.offset, max(0, len(w.tasks)-w.page()))
			if w.cursor >= w.offset+w.page() {
				w.cursor = -1
			}
		}
	case 0xf: // WM_PAINT
		w.paint(hwnd)
	case 0x14:
		return 1 // Erased in the back buffer.
	case 0x100: // WM_KEYDOWN
		if w.key(a) {
			return 0
		}
		return sideCall(sideUser, "DefWindowProcW", hwnd, msg, a, b)
	case 0x113:
		w.refresh()
	case 0x201: // WM_LBUTTONDOWN
		w.click(int(int16(b))*96/w.dpi, int(int16(b>>16))*96/w.dpi)
	case 0x20a:
		w.wheel += int(int16(a >> 16))
		if delta := w.wheel / 120; delta != 0 {
			w.scroll(-delta * 2)
			w.wheel %= 120
		}
	case 0x2e0: // WM_DPICHANGED, use the OS-provided monitor bounds.
		w.dpi = int(a & 0xffff)
		var r sideRect
		sideCall(sideKernel, "RtlMoveMemory", uintptr(unsafe.Pointer(&r)), b, unsafe.Sizeof(r))
		sideCall(sideUser, "SetWindowPos", hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x14)
		w.redraw()
	case sideLoaded:
		select {
		case snap := <-w.results:
			w.snapshot = snap
			w.ready, w.busy = true, false
			w.update()
		default:
		}
	default:
		return sideCall(sideUser, "DefWindowProcW", hwnd, msg, a, b)
	}
	return 0
}

func sideColor(rgb int) uintptr { return uintptr(rgb>>16 | rgb&0xff00 | (rgb&255)<<16) }
func sideStage(stage string) (string, int) {
	switch stage {
	case "running":
		return "执行中", sideAccent
	case "replied":
		return "已回复", 0x14825a
	case "stopped":
		return "中断", 0xbc3a30
	default:
		return "最近", sideMuted
	}
}

func (w *sideWindow) paint(hwnd uintptr) {
	var ps struct {
		dc                 uintptr
		erase              int32
		rect               sideRect
		restore, incUpdate int32
		reserved           [32]byte
	}
	screen := sideCall(sideUser, "BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	defer sideCall(sideUser, "EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	if w.width < 30 || w.height < 30 {
		return
	}
	cx, cy := uintptr(w.px(w.width)+2), uintptr(w.px(w.height)+2)
	dc := sideCall(sideGDI, "CreateCompatibleDC", screen)
	bmp := sideCall(sideGDI, "CreateCompatibleBitmap", screen, cx, cy)
	old := sideCall(sideGDI, "SelectObject", dc, bmp)
	sideCall(sideGDI, "SelectObject", dc, sideCall(sideGDI, "GetStockObject", 18)) // DC_BRUSH
	sideCall(sideGDI, "SelectObject", dc, sideCall(sideGDI, "GetStockObject", 8))  // NULL_PEN
	sideCall(sideGDI, "SetBkMode", dc, 1)
	font := func(size, weight int) uintptr {
		face := sideString("Microsoft YaHei UI")
		f := sideCall(sideGDI, "CreateFontW", uintptr(-w.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
		runtime.KeepAlive(face)
		return f
	}
	small, regular, bold := font(12, 400), font(14, 400), font(13, 600)
	box := func(x, y, r, b, curve, color int) {
		sideCall(sideGDI, "SetDCBrushColor", dc, sideColor(color))
		d := uintptr(w.px(curve))
		sideCall(sideGDI, "RoundRect", dc, uintptr(w.px(x)), uintptr(w.px(y)), uintptr(w.px(r)), uintptr(w.px(b)), d, d)
	}
	text := func(s string, x, y, r, b int, f uintptr, color, align int) {
		rect := sideRect{int32(w.px(x)), int32(w.px(y)), int32(w.px(r)), int32(w.px(b))}
		sideCall(sideGDI, "SetTextColor", dc, sideColor(color))
		sideCall(sideGDI, "SelectObject", dc, f)
		flags := align | 0x8824 // NOPREFIX, END_ELLIPSIS, SINGLELINE, VCENTER
		if align < 0 {
			flags = 0x8810 // WORD_BREAK for multiline warnings
		}
		str := sideString(s)
		sideCall(sideUser, "DrawTextW", dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), uintptr(flags))
		runtime.KeepAlive(str)
	}
	width, height := w.width, w.height
	box(0, 0, width+2, height+2, 0, 0xffffff)
	box(12, 11, width-12, 47, 15, 0xeff3f8)
	for i, name := range sideFilters {
		x, r := 12+i*(width-24)/3, 12+(i+1)*(width-24)/3
		color := sideMuted
		if i == w.filter {
			box(x+3, 14, r-3, 44, 12, 0xffffff)
			color = sideAccent
		}
		text(name, x, 11, r, 47, bold, color, 1)
	}
	if w.snapshot.Warning != "" {
		box(12, 54, width-12, 134, 12, 0xfff6e5)
		text(w.snapshot.Warning, 19, 59, width-19, 131, small, 0x85500a, -1)
	}
	if len(w.tasks) == 0 {
		empty := "还没有可显示的任务"
		if !w.ready {
			empty = "正在读取本机任务…"
		} else if w.snapshot.Warning != "" && len(w.snapshot.Tasks) == 0 {
			empty = "等待下次刷新"
		}
		text(empty, 8, w.top()+20, width-8, w.top()+60, regular, sideMuted, 1)
		if w.ready && w.snapshot.Warning == "" {
			label := "Codex 或 WorkBuddy"
			if w.filter != 0 {
				label = sideFilters[w.filter]
			}
			text("请先在 "+label+" 中发起对话。", 4, w.top()+60, width-4, w.top()+84, small, sideMuted, 1)
		}
	}
	end := min(w.offset+w.page(), len(w.tasks))
	for i := w.offset; i < end; i++ {
		task := w.tasks[i]
		y := w.top() + (i-w.offset)*sideRow
		label, color := sideStage(task.Stage)
		if i == w.cursor {
			box(8, y, width-8, y+sideRow-1, 14, 0xf0f6ff)
		}
		box(17, y+14, 25, y+22, 8, color)
		text(label, 31, y+6, 82, y+30, small, color, 0)
		text(task.Source, 85, y+6, width-100, y+30, small, sideMuted, 0)
		text(task.Time, width-99, y+6, width-17, y+30, small, sideMuted, 2)
		text(strings.Join(strings.Fields(task.Title), " "), 17, y+29, width-17, y+56, regular, sideInk, 0)
		box(16, y+sideRow-1, width-16, y+sideRow, 0, 0xe9eef5)
	}
	box(0, height-sideFooter, width+2, height+2, 0, 0xf4f7fa)
	hint := "每 5 秒刷新"
	if len(w.tasks) > 0 {
		hint = fmt.Sprintf("%d–%d / %d　点标题回到对话", w.offset+1, end, len(w.tasks))
	}
	text(hint, 14, height-sideFooter, width-94, height, small, sideMuted, 0)
	if len(w.tasks) > w.page() {
		up, down := 0xa0acbe, 0xa0acbe
		if w.offset > 0 {
			up = sideAccent
		}
		if end < len(w.tasks) {
			down = sideAccent
		}
		text("上一页", width-88, height-sideFooter, width-46, height, small, up, 1)
		text("下一页", width-46, height-sideFooter, width-4, height, small, down, 1)
	}
	sideCall(sideGDI, "BitBlt", screen, 0, 0, cx, cy, dc, 0, 0, 0xcc0020)
	sideCall(sideGDI, "SelectObject", dc, old)
	sideCall(sideGDI, "DeleteDC", dc)
	for _, obj := range []uintptr{bmp, small, regular, bold} {
		sideCall(sideGDI, "DeleteObject", obj)
	}
}

func runUI() {
	if set := sideUser.NewProc("SetProcessDpiAwarenessContext"); set.Find() == nil {
		set.Call(^uintptr(3))
	}
	w := &sideWindow{dpi: 96, cursor: -1, results: make(chan Snapshot, 1)}
	if get := sideUser.NewProc("GetDpiForSystem"); get.Find() == nil {
		if dpi, _, _ := get.Call(); dpi > 0 {
			w.dpi = int(dpi)
		}
	}
	class := sideClass{
		proc:   syscall.NewCallback(w.proc),
		module: sideCall(sideKernel, "GetModuleHandleW", 0),
		cursor: sideCall(sideUser, "LoadCursorW", 0, 32512),
		name:   sideString("XiaoSideWindow"),
	}
	if sideCall(sideUser, "RegisterClassW", uintptr(unsafe.Pointer(&class))) == 0 {
		sideAlert(0, "无法创建小Side 的窗口。")
		return
	}
	const style = 0x00ca0000 // CAPTION | SYSMENU | MINIMIZEBOX
	const exStyle = 8        // TOPMOST
	var area sideRect
	if sideCall(sideUser, "SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&area)), 0) == 0 {
		area.right = int32(sideCall(sideUser, "GetSystemMetrics", 0))
		area.bottom = int32(sideCall(sideUser, "GetSystemMetrics", 1))
	}
	rect := sideRect{right: int32(w.px(292)), bottom: int32(w.px(602))}
	if adjust := sideUser.NewProc("AdjustWindowRectExForDpi"); adjust.Find() == nil {
		adjust.Call(uintptr(unsafe.Pointer(&rect)), style, 0, exStyle, uintptr(w.dpi))
	} else {
		sideCall(sideUser, "AdjustWindowRectEx", uintptr(unsafe.Pointer(&rect)), style, 0, exStyle)
	}
	gap := int32(w.px(12))
	width, height := min(rect.right-rect.left, area.right-area.left-gap*2), min(rect.bottom-rect.top, area.bottom-area.top-gap*2)
	x, y := area.right-width-gap, area.top+(area.bottom-area.top-height)/2
	title := sideString("小Side")
	w.hwnd = sideCall(sideUser, "CreateWindowExW", exStyle, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(title)), style, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, class.module, 0)
	runtime.KeepAlive(title)
	runtime.KeepAlive(class)
	if w.hwnd == 0 {
		sideAlert(0, "小Side 启动失败，请重新打开。")
		return
	}
	sideCall(sideUser, "ShowWindow", w.hwnd, 5)
	sideCall(sideUser, "SetTimer", w.hwnd, 1, 5000, 0)
	w.refresh()
	var msg struct {
		hwnd     uintptr
		msg      uint32
		a, b     uintptr
		time     uint32
		x, y     int32
		reserved uint32
	}
	for int32(sideCall(sideUser, "GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		sideCall(sideUser, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		sideCall(sideUser, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
}
