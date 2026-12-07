package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type ptr = uintptr

var u = syscall.NewLazyDLL("user32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var s32 = syscall.NewLazyDLL("shell32.dll")
var k32 = syscall.NewLazyDLL("kernel32.dll")
var wts = syscall.NewLazyDLL("wtsapi32.dll")

func c(d *syscall.LazyDLL, n string, a ...ptr) ptr { r, _, _ := d.NewProc(n).Call(a...); return r }
func p[T any](v *T) ptr                            { return ptr(unsafe.Pointer(v)) }
func w(v string) *uint16                           { r, _ := syscall.UTF16PtrFromString(v); return r }
func z(v int) ptr                                  { return ptr(v) }

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type wc struct {
	Style                                  uint32
	Proc                                   ptr
	Cls, Wnd                               int32
	Inst, Icon, Cursor, Brush, Menu, Class ptr
}
type msgT struct {
	H       ptr
	M       uint32
	W, L    ptr
	Time    uint32
	P       point
	Private uint32
}
type ps struct {
	H               ptr
	E               int32
	R               rect
	Restore, Update int32
	Reserved        [32]byte
}
type nid struct {
	Size                uint32
	H                   ptr
	ID, Flags, Callback uint32
	Icon                ptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Ver                 uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	Balloon             ptr
}
type cfgT struct{ Eyes, Posture, Corner int }

var cfg = cfgT{20, 30, 0}
var hwnd, inst, icon, taskbar ptr
var sched schedule
var kind, hover, scale int
var showUntil, pauseUntil time.Time
var paused, preview, closing bool
var locked, sleeping, displayOff bool
var work workClock

// GUID_CONSOLE_DISPLAY_STATE (Windows sends a DWORD with the new state).
var consoleDisplay = syscall.GUID{Data1: 0x6fe69556, Data2: 0x704a, Data3: 0x47a0, Data4: [8]byte{0x8f, 0x24, 0xc2, 0x8d, 0x93, 0x6f, 0xda, 0x47}}

const trayMsg = 0x8001

var bg = rgb(18, 25, 32)
var edge = rgb(39, 53, 64)
var white = rgb(240, 246, 247)
var muted = rgb(166, 181, 190)
var mint = rgb(118, 230, 179)

func rgb(r, g, b uint32) ptr { return ptr(r | g<<8 | b<<16) }
func load() {
	b, _ := os.ReadFile(cf())
	var f cfgT
	if json.Unmarshal(b, &f) == nil && f.Eyes >= 1 && f.Eyes <= 120 && f.Posture >= 1 && f.Posture <= 240 && f.Corner >= 0 && f.Corner < 4 {
		cfg = f
	}
}
func cf() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "BreakBuddy", "settings.json") }
func save() {
	path := cf()
	if os.MkdirAll(filepath.Dir(path), 0700) == nil {
		b, _ := json.MarshalIndent(cfg, "", "  ")
		_ = os.WriteFile(path, b, 0600)
	}
}
func px(i int) int { return (i*scale + 48) / 96 }
func nn(act ptr) {
	n := nid{Size: uint32(unsafe.Sizeof(nid{})), H: hwnd, ID: 1, Flags: 7, Callback: trayMsg, Icon: icon}
	copy(n.Tip[:], syscall.StringToUTF16("BreakBuddy · Перерывы для глаз и спины"))
	c(s32, "Shell_NotifyIconW", act, p(&n))
}
func main() {
	runtime.LockOSThread()
	c(u, "SetProcessDpiAwarenessContext", ^ptr(3))
	var err error
	name := w("Local\\BreakBuddy.Desktop.Singleton")
	m, _, e := k32.NewProc("CreateMutexW").Call(0, 0, p(name))
	err = e
	if m == 0 {
		return
	}
	defer c(k32, "CloseHandle", m)
	if err == syscall.Errno(183) {
		return
	}
	load()
	inst = c(k32, "GetModuleHandleW", 0)
	icon = c(u, "LoadIconW", inst, 101)
	if icon == 0 {
		icon = c(u, "LoadIconW", 0, 32512)
	}
	cl := w("BreakBuddyWindow")
	cur := c(u, "LoadCursorW", 0, 32512)
	wc0 := wc{Proc: syscall.NewCallback(proc), Inst: inst, Icon: icon, Cursor: cur, Class: p(cl)}
	if c(u, "RegisterClassW", p(&wc0)) == 0 {
		return
	}
	hwnd = c(u, "CreateWindowExW", 0x08000088, p(cl), p(w("BreakBuddy")), 0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	taskbar = c(u, "RegisterWindowMessageW", p(w("TaskbarCreated")))
	nn(0)
	if c(u, "SetTimer", hwnd, 1, 1000, 0) == 0 {
		c(u, "MessageBoxW", 0, p(w("Не удалось запустить таймер напоминаний.")), p(w("BreakBuddy")), 0x10)
		c(u, "DestroyWindow", hwnd)
		return
	}
	if c(wts, "WTSRegisterSessionNotification", hwnd, 0) != 0 {
		defer c(wts, "WTSUnRegisterSessionNotification", hwnd)
	}
	if n := c(u, "RegisterPowerSettingNotification", hwnd, p(&consoleDisplay), 0); n != 0 {
		defer c(u, "UnregisterPowerSettingNotification", n)
	}
	work.update(time.Now(), false)
	sched.reset(work.now(), cfg.Eyes, cfg.Posture)
	if len(os.Args) > 1 && os.Args[1] == "--preview" {
		show(Both, true)
	}
	var m0 msgT
	for {
		r := int32(c(u, "GetMessageW", p(&m0), 0, 0, 0))
		if r <= 0 {
			break
		}
		c(u, "TranslateMessage", p(&m0))
		c(u, "DispatchMessageW", p(&m0))
	}
}
func hide() { c(u, "ShowWindow", hwnd, 0); kind = 0; hover = 0; preview = false }

func tick() {
	now := time.Now()
	blocked := paused || now.Before(pauseUntil) || locked || sleeping || displayOff
	work.update(now, blocked)
	if kind != 0 && (now.After(showUntil) || blocked && !preview) {
		hide()
	}
	if blocked {
		return
	}
	if k := sched.next(work.now(), cfg.Eyes, cfg.Posture); k != 0 {
		if kind != 0 && !preview {
			k |= kind
		}
		show(k, false)
	}
}

type powerSetting struct {
	GUID syscall.GUID
	Size uint32
	Data uint32
}

func powerEvent(event, param ptr) {
	switch event {
	case 4: // PBT_APMSUSPEND
		sleeping = true
	case 7, 18: // PBT_APMRESUMESUSPEND, PBT_APMRESUMEAUTOMATIC
		sleeping = false
	case 0x8013: // PBT_POWERSETTINGCHANGE
		if param != 0 {
			d := (*powerSetting)(unsafe.Pointer(param))
			if d.GUID == consoleDisplay && d.Size == 4 {
				displayOff = d.Data == 0
			}
		}
	default:
		return
	}
	tick()
}

func show(k int, test bool) {
	kind = k
	preview = test
	hover = 0
	showUntil = time.Now().Add(60 * time.Second)
	var r rect
	if c(u, "SystemParametersInfoW", 48, 0, p(&r), 0) == 0 {
		r = rect{0, 0, int32(c(u, "GetSystemMetrics", 0)), int32(c(u, "GetSystemMetrics", 1))}
	}
	scale = int(c(u, "GetDpiForWindow", hwnd))
	if scale < 96 {
		scale = 96
	}
	ww, hh := px(370), px(225)
	pad := px(20)
	x, y := int(r.R)-ww-pad, int(r.B)-hh-pad
	if cfg.Corner == 1 || cfg.Corner == 3 {
		x = int(r.L) + pad
	}
	if cfg.Corner >= 2 {
		y = int(r.T) + pad
	}
	rr := c(g, "CreateRoundRectRgn", 0, 0, z(ww+1), z(hh+1), z(px(27)), z(px(27)))
	if c(u, "SetWindowRgn", hwnd, rr, 1) == 0 {
		c(g, "DeleteObject", rr)
	}
	c(u, "SetWindowPos", hwnd, ^ptr(0), z(x), z(y), z(ww), z(hh), 0x0050)
	c(u, "InvalidateRect", hwnd, 0, 0)
}
func mouse(l ptr) int {
	x := int(int16(l))
	y := int(int16(l >> 16))
	if x >= px(323) && x < px(358) && y >= px(12) && y < px(46) {
		return 3
	}
	if y >= px(169) && y < px(206) {
		if x >= px(23) && x < px(180) {
			return 1
		}
		if x >= px(191) && x < px(347) {
			return 2
		}
	}
	return 0
}
func proc(h, m, wp, lp ptr) ptr {
	if m == taskbar && taskbar != 0 {
		nn(0)
		return 0
	}
	switch m {
	case trayMsg:
		if lp == 0x205 || lp == 0x202 || lp == 0x7b {
			menu()
			return 0
		}
	case 0x218: // WM_POWERBROADCAST
		powerEvent(wp, lp)
		return 1
	case 0x2b1: // WM_WTSSESSION_CHANGE
		switch wp {
		case 7: // WTS_SESSION_LOCK
			locked = true
		case 8: // WTS_SESSION_UNLOCK
			locked = false
		default:
			return 0
		}
		tick()
		return 0
	case 0x113: // WM_TIMER
		if wp == 1 {
			tick()
		}
		return 0
	case 0x0F:
		paint(h)
		return 0
	case 0x14:
		return 1
	case 0x21:
		return 3 // MA_NOACTIVATE, don't steal focus
	case 0x200:
		v := mouse(lp)
		if v != hover {
			hover = v
			c(u, "InvalidateRect", h, 0, 0)
		}
		if hover != 0 {
			c(u, "SetCursor", c(u, "LoadCursorW", 0, 32649))
		}
		return 0
	case 0x202:
		v := mouse(lp)
		if v > 0 && kind != 0 {
			if v == 2 && !preview {
				sched.postpone(work.now(), kind)
			}
			hide()
		}
		return 0
	case 0x2e0:
		if kind != 0 {
			show(kind, preview)
		}
		return 0
	case 0x10:
		if !closing {
			hide()
			return 0
		}
	case 0x02:
		nn(2)
		c(u, "PostQuitMessage", 0)
		return 0
	}
	return c(u, "DefWindowProcW", h, m, wp, lp)
}
func ap(m, flags, id ptr, label string) { c(u, "AppendMenuW", m, flags, id, p(w(label))) }
func choices(m ptr, name string, vals []string, selected, start int) {
	sub := c(u, "CreatePopupMenu")
	for i, val := range vals {
		flag := ptr(0)
		if i == selected {
			flag = 8
		}
		ap(sub, flag, ptr(start+i), val)
	}
	ap(m, 16, sub, name)
}
func menu() {
	m := c(u, "CreatePopupMenu")
	if m == 0 {
		return
	}
	defer c(u, "DestroyMenu", m)
	ap(m, 1, 0, "BreakBuddy")
	ap(m, 0, 1, "Показать пример")
	if paused || time.Now().Before(pauseUntil) {
		ap(m, 0, 3, "Включить напоминания")
	} else {
		ap(m, 0, 2, "Тихий час")
		ap(m, 0, 4, "Пауза до включения")
	}
	ap(m, 0x800, 0, "")
	ee := []int{15, 20, 25, 30, 45}
	pp := []int{30, 45, 60, 90, 120}
	labels := func(v []int, k int) ([]string, int) {
		out := []string{}
		sel := -1
		for i, a := range v {
			out = append(out, strconv.Itoa(a)+" мин")
			if a == k {
				sel = i
			}
		}
		return out, sel
	}
	a, i := labels(ee, cfg.Eyes)
	choices(m, "Перерыв для глаз", a, i, 10)
	a, i = labels(pp, cfg.Posture)
	choices(m, "Смена позы", a, i, 20)
	choices(m, "Положение карточки", []string{"Справа снизу", "Слева снизу", "Справа сверху", "Слева сверху"}, cfg.Corner, 30)
	ap(m, 0x800, 0, "")
	ap(m, 0, 9, "Выход")
	var pt point
	c(u, "GetCursorPos", p(&pt))
	c(u, "SetForegroundWindow", hwnd)
	v := int(c(u, "TrackPopupMenu", m, 0x102, z(int(pt.X)), z(int(pt.Y)), 0, hwnd, 0))
	c(u, "PostMessageW", hwnd, 0, 0, 0)
	now := time.Now()
	switch {
	case v == 1:
		show(Both, true)
	case v == 2:
		hide()
		pauseUntil = now.Add(time.Hour)
		work.update(now, true)
	case v == 3:
		hide()
		paused = false
		pauseUntil = time.Time{}
		work.update(now, locked || sleeping || displayOff)
	case v == 4:
		hide()
		paused = true
		work.update(now, true)
	case v == 9:
		closing = true
		c(u, "DestroyWindow", hwnd)
	case v >= 10 && v < 15:
		cfg.Eyes = ee[v-10]
		sched.eye = work.now().Add(time.Duration(cfg.Eyes) * time.Minute)
		save()
	case v >= 20 && v < 25:
		cfg.Posture = pp[v-20]
		sched.pose = work.now().Add(time.Duration(cfg.Posture) * time.Minute)
		save()
	case v >= 30 && v < 34:
		cfg.Corner = v - 30
		save()
		if kind != 0 {
			show(kind, preview)
		}
	}
}
func box(dc ptr, x, y, ww, hh, r int, fill, outline ptr) {
	b := c(g, "CreateSolidBrush", fill)
	pen := c(g, "CreatePen", 0, 1, outline)
	ob := c(g, "SelectObject", dc, b)
	op := c(g, "SelectObject", dc, pen)
	c(g, "RoundRect", dc, z(px(x)), z(px(y)), z(px(x+ww)), z(px(y+hh)), z(px(r)), z(px(r)))
	c(g, "SelectObject", dc, ob)
	c(g, "SelectObject", dc, op)
	c(g, "DeleteObject", b)
	c(g, "DeleteObject", pen)
}
func label(dc ptr, x, y, ww, hh, sz, weight int, color ptr, t string, center bool) {
	f := c(g, "CreateFontW", z(-px(sz)), 0, 0, 0, z(weight), 0, 0, 0, 1, 0, 0, 5, 0, p(w("Segoe UI")))
	old := c(g, "SelectObject", dc, f)
	c(g, "SetBkMode", dc, 1)
	c(g, "SetTextColor", dc, color)
	r := rect{int32(px(x)), int32(px(y)), int32(px(x + ww)), int32(px(y + hh))}
	flags := ptr(0x824)
	if center {
		flags |= 1
	}
	c(u, "DrawTextW", dc, p(w(t)), ^ptr(0), p(&r), flags)
	c(g, "SelectObject", dc, old)
	c(g, "DeleteObject", f)
}
func line(dc ptr, x, y int, col ptr, coords ...int) {
	pe := c(g, "CreatePen", 0, z(px(2)), col)
	o := c(g, "SelectObject", dc, pe)
	c(g, "MoveToEx", dc, z(px(x)), z(px(y)), 0)
	for i := 0; i+1 < len(coords); i += 2 {
		c(g, "LineTo", dc, z(px(coords[i])), z(px(coords[i+1])))
	}
	c(g, "SelectObject", dc, o)
	c(g, "DeleteObject", pe)
}
func paint(h ptr) {
	var ps0 ps
	target := c(u, "BeginPaint", h, p(&ps0))
	defer c(u, "EndPaint", h, p(&ps0))
	if scale == 0 {
		scale = 96
	}
	dc := c(g, "CreateCompatibleDC", target)
	if dc == 0 {
		return
	}
	bm := c(g, "CreateCompatibleBitmap", target, z(px(370)), z(px(225)))
	ob := c(g, "SelectObject", dc, bm)
	defer func() { c(g, "SelectObject", dc, ob); c(g, "DeleteObject", bm); c(g, "DeleteDC", dc) }()
	rc := rect{0, 0, int32(px(370)), int32(px(225))}
	br := c(g, "CreateSolidBrush", bg)
	c(u, "FillRect", dc, p(&rc), br)
	c(g, "DeleteObject", br)
	box(dc, 0, 0, 370, 225, 27, bg, edge)
	box(dc, 23, 19, 29, 29, 13, rgb(30, 58, 53), rgb(38, 77, 65))
	line(dc, 30, 34, mint, 34, 34, 37, 28, 40, 39, 43, 34, 46, 34)
	label(dc, 62, 20, 255, 26, 12, 700, mint, "BREAKBUDDY  /  "+map[bool]string{true: "ПРИМЕР", false: "МИКРОПЕРЕРЫВ"}[preview], false)
	if hover == 3 {
		box(dc, 324, 15, 30, 29, 10, edge, edge)
	}
	line(dc, 334, 25, muted, 344, 35)
	line(dc, 344, 25, muted, 334, 35)
	title := "Дай глазам паузу"
	desc1 := "Посмотри вдаль (около 6 м) на 20 секунд."
	desc2 := ""
	if kind == Both {
		title = "Время выдохнуть"
		desc2 = "Затем смени позу или ненадолго встань."
	}
	if kind == Posture {
		title = "Смени позу"
		desc1 = "Расслабь плечи и поменяй положение."
		desc2 = "Если удобно, встань и немного пройдись."
	}
	label(dc, 23, 57, 324, 38, 27, 700, white, title, false)
	for i, text := range []string{desc1, desc2} {
		if strings.TrimSpace(text) != "" {
			label(dc, 24, 105+i*22, 324, 21, 14, 400, muted, text, false)
		}
	}
	yes, no := mint, rgb(28, 38, 47)
	if hover == 1 {
		yes = rgb(153, 246, 202)
	}
	if hover == 2 {
		no = rgb(39, 53, 64)
	}
	box(dc, 23, 169, 157, 37, 16, yes, yes)
	box(dc, 191, 169, 156, 37, 16, no, edge)
	line(dc, 64, 187, bg, 68, 191, 75, 183)
	label(dc, 81, 169, 85, 37, 14, 700, bg, "Готово", false)
	label(dc, 191, 169, 156, 37, 14, 600, white, "Не сейчас", true)
	c(g, "BitBlt", target, 0, 0, z(px(370)), z(px(225)), dc, 0, 0, 0x00CC0020)
}
