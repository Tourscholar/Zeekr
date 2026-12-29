package main

import (
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"zeekrlite/internal/phone"
	z "zeekrlite/internal/zeekr"
)

// Tesla design language (awesome-design-md): radical subtraction.
// White canvas, carbon/graphite/pewter text, no borders, shadows
// or gradients; electric blue reserved for the primary CTA only;
// weights 400/500, UI text clustered at 14px, whitespace frames
// the car. Semantic green/orange only where they carry meaning.
var (
	bg     = s.Hex("#FFFFFF") // white canvas
	ink    = s.Hex("#171A20") // carbon dark
	soft   = s.Hex("#5C5E62") // pewter
	slab   = s.Hex("#FFFFFF")
	line   = s.Hex("#F0F0F0") // cloud gray hairline
	mint   = s.Hex("#34C759") // semantic only
	accent = s.Hex("#3E6AE1") // electric blue, primary CTA only
	amber  = s.Hex("#B94E07") // warning text, semantic only
	well   = s.Hex("#F4F4F4") // light ash
	grey   = "#8E8E8E"        // silver fog icons
	full   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	across = s.Of(s.Width(s.Fill), s.Align(s.Center))
)

func text(v string, size float32, col s.Color, weight s.Weight) {
	ui.Text(v).Style(s.TextColor(col), s.FontSize(size), s.FontWeight(weight))
}
func gap(n float32)          { ui.Box().Style(s.Height(n), s.NoShrink(true)) }
func (a *app) waiting() bool { return a.busy.Get() != "" }
func (a *app) button(label string, primary bool, fn func()) {
	// Tesla: carbon primary, white hairline secondary; blue is link-only.
	back, fg := slab, ink
	if primary {
		back, fg = ink, slab
	}
	ui.Row().Style(across, s.Height(48), s.Justify(s.Center), s.Background(back), s.BorderWidth(1), s.BorderColor(line), s.Radius(4)).Role(ui.RoleButton).Focusable().Label(label).Disabled(a.waiting).OnClick(fn).Children(func() { text(label, 14, fg, s.Medium) })
}
func (a *app) action(label string, fn func()) {
	ui.Row().Style(s.Height(48), s.MinWidth(48), s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleButton).Label(label).Focusable().Disabled(a.waiting).OnClick(fn).Children(func() { text(label, 15, soft, s.Medium) })
}
func (a *app) iconAction(key, label string, fn func()) {
	ui.Row().Style(s.Height(40), s.Width(40), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleButton).Label(label).Focusable().Disabled(a.waiting).OnClick(fn).Children(func() { glyph(key, 19) })
}

func (a *app) notice() {
	ui.Dynamic(func() {
		if msg := a.busy.Get(); msg != "" && a.page != "home" {
			gap(12)
			text(msg+"…", 13, soft, s.Regular)
		} else if msg := a.message.Get(); msg != "" {
			gap(12)
			text(msg, 14, amber, s.Regular)
		}
	})
	if a.warning != "" {
		gap(10)
		text(a.warning, 13, amber, s.Regular)
	}
}
func (a *app) loading() {
	ui.Column().Style(full, s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Spinner().Label("正在加载").Style(s.Width(22), s.Height(22), s.TextColor(soft))
		text("正在加载", 13, soft, s.Regular)
	})
}
func (a *app) view() {
	c := ui.Current()
	theme := ui.LightTheme()
	theme.Background = bg
	theme.Surface = slab
	theme.Border = line
	theme.Text = ink
	theme.TextMuted = soft
	theme.Accent = accent
	c.SetTheme(theme)
	ui.Column().Style(full, s.Background(bg), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(a.viewID.Get, func(_ int) {
			if a.page == "account" || a.page == "map" || a.page == "model" || a.page == "pic" || strings.HasPrefix(a.page, "detail:") {
				ui.Shortcut(0, ui.KeyBack, func() { a.closeMap(); a.navigate("home") })
			}
			if a.page == "pic" {
				a.picPage()
				return
			}
			if a.page == "map" {
				a.mapPage()
				return
			}
			if a.page == "model" {
				a.modelPage()
				return
			}
			if a.booting {
				a.loading()
				return
			}
			if a.page == "home" {
				a.homePage()
				return
			}
			if a.page == "login" {
				a.loginPage()
				return
			}
			scroll := ui.ScrollView().Style(full, s.MaxWidth(560))
			scroll.TrackScroll(a.pageScroll)
			scroll.Children(func() {
				padding := s.Padding(16, 22, 34, 22)
				if strings.HasPrefix(a.page, "detail:") {
					padding = s.Padding(16, 16, 32, 16)
				}
				ui.Column().Style(s.Width(s.Fill), padding).Children(func() {
					switch a.page {
					case "list":
						a.list()
					case "account":
						a.account()
					default:
						if strings.HasPrefix(a.page, "detail:") {
							a.detailPage(strings.TrimPrefix(a.page, "detail:"))
						}
					}
				})
			})
		})
	})
	c.Post(a.resume)
}

// loginPage mirrors the official sign-in layout: misty gradient,
// welcome line over a wide-tracked wordmark, underline fields,
// one large primary button. No filing footer,
// no fake settings entry.
func (a *app) loginPage() {
	grad := ui.LinearGradient{From: s.Hex("#FFFFFF"), To: s.Hex("#FFFFFF"), Angle: 155, Oklab: true}
	scroll := ui.ScrollView().Style(full, s.MaxWidth(560))
	scroll.TrackScroll(a.pageScroll)
	scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(720), ui.GradientFill(grad), s.Padding(18, 24, 40, 24)).Children(func() {
			// Close returns to the phone step / clears the form.
			ui.Row().Style(across).Children(func() {
				ui.Row().Style(s.Height(40), s.Width(40), s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleButton).Label("关闭").Focusable().Disabled(a.waiting).OnClick(func() {
					if a.codeStep.Peek() {
						a.codeStep.Set(false)
						a.code.Set("")
					} else {
						a.phone.Set("")
					}
					a.message.Set("")
				}).Children(func() { text("×", 26, ink, s.Regular) })
			})
			gap(64)
			text("欢迎登录", 17, soft, s.Regular)
			gap(10)
			ui.Text("ZEEKR").Style(s.FontSize(44), s.TextColor(ink), s.FontWeight(s.Semibold), s.LetterSpacing(10), s.LineHeight(1.1))
			gap(64)
			ui.Dynamic(func() {
				if a.codeStep.Get() {
					a.codeStepView()
				} else {
					a.phoneStepView()
				}
			})
			a.notice()
			gap(28)
			text("非官方只读应用。登录可能使官方 App 退出。", 13, soft, s.Regular)
		})
	})
}

func underline() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Hex("#D8DEE6")))
}

func (a *app) phoneStepView() {
	ui.Row().Style(across, s.Height(56), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			text("+86", 22, ink, s.Regular)
			glyphTint("more", 14, grey)
		})
		f := ui.TextInputBase(a.phone).Placeholder("请输入手机号").Keyboard(ui.KeyboardPhone).Autofill(ui.AutofillPhone)
		f.Label("手机号").Style(s.Grow(1), s.Width(0), s.Height(52), s.FontSize(21), s.TextColor(ink), s.Padding(8, 2)).Disabled(a.waiting)
	})
	underline()
	gap(30)
	ui.Dynamic(func() {
		ready := validPhone(strings.TrimSpace(a.phone.Get())) && a.cooldown.Get() == 0 && !a.waiting()
		back, fg := s.Hex("#D9DDE2"), slab
		if ready {
			back, fg = accent, slab
		}
		label := "获取验证码"
		if t := a.cooldown.Get(); t > 0 {
			label = fmt.Sprintf("%d 秒后重发", t)
		}
		ui.Row().Style(across, s.Height(56), s.Justify(s.Center), s.Background(back), s.Radius(4)).Role(ui.RoleButton).Focusable().Label(label).Disabled(func() bool { return !ready }).OnClick(a.send).Children(func() { text(label, 17, fg, s.Medium) })
	})
}

func (a *app) codeStepView() {
	text("验证码已发送至 +86 "+maskPhone(strings.TrimSpace(a.phone.Peek())), 14, soft, s.Regular)
	gap(18)
	ui.Row().Style(across, s.Height(56), s.Gap(8)).Children(func() {
		f := ui.TextInputBase(a.code).Placeholder("请输入验证码").Keyboard(ui.KeyboardNumber).Autofill(ui.AutofillOneTimeCode)
		f.Label("短信验证码").Style(s.Grow(1), s.Width(0), s.Height(52), s.FontSize(21), s.TextColor(ink), s.Padding(8, 2)).Disabled(a.waiting)
		ui.Row().Style(s.Height(48), s.Align(s.Center), s.MinWidth(88), s.Justify(s.Center)).Role(ui.RoleButton).Label("重新获取验证码").Focusable().Disabled(func() bool { return a.waiting() || a.cooldown.Get() > 0 }).OnClick(a.send).Children(func() {
			ui.Text(func() string {
				if t := a.cooldown.Get(); t > 0 {
					return fmt.Sprintf("%d 秒后重发", t)
				}
				return "重新获取"
			}).Style(s.FontSize(14), s.TextColor(accent), s.FontWeight(s.Medium))
		})
	})
	underline()
	gap(30)
	ui.Dynamic(func() {
		ready := len(strings.TrimSpace(a.code.Get())) >= 4 && !a.waiting()
		back := s.Hex("#D9DDE2")
		if ready {
			back = accent
		}
		ui.Row().Style(across, s.Height(56), s.Justify(s.Center), s.Background(back), s.Radius(4)).Role(ui.RoleButton).Focusable().Label("登录").Disabled(func() bool { return !ready }).OnClick(a.login).Children(func() { text("登录", 17, slab, s.Medium) })
	})
}

func maskPhone(p string) string {
	if len(p) != 11 {
		return p
	}
	return p[:3] + "****" + p[7:]
}
func vinLabel(v z.Vehicle) string {
	if strings.TrimSpace(v.ID) == "" {
		return "车架号未知"
	}
	return v.ID
}
func (a *app) list() {
	gap(10)
	text("选择车辆", 22, ink, s.Semibold)
	gap(20)
	for i, v := range a.vehicles {
		a.button(vinLabel(v), false, func() { a.selectCar(i) })
		gap(12)
	}
	a.notice()
	gap(18)
	a.button("刷新车辆列表", true, a.load)
	gap(12)
	a.button("退出登录", false, a.logout)
}
func (a *app) account() {
	ui.Row().Style(across).Children(func() {
		text("我的车辆", 20, ink, s.Semibold)
		ui.Spacer()
		a.action("返回", func() { a.navigate("home") })
	})
	gap(20)
	for i, v := range a.vehicles {
		a.button(vinLabel(v), i == a.index, func() { a.selectCar(i) })
		gap(10)
	}
	gap(18)
	a.button("重新获取车辆列表", false, func() { a.navigate("list"); a.load() })
	gap(10)
	a.button("退出登录并移除凭据", false, a.logout)
}
func num(v *float64, unit string) string {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return "—"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", *v), ".0") + unit
}
func flag(v *bool, yes, no string) string {
	if v == nil {
		return "未知"
	}
	if *v {
		return yes
	}
	return no
}
func relativeUpdated(t time.Time) string {
	if t.IsZero() {
		return "尚未查询"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "刚刚更新"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前更新", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前更新", int(d.Hours()))
	default:
		return t.Local().Format("01-02 15:04 更新")
	}
}

func sleepLabel(d z.Status) string {
	if d.EngineOn != nil && !*d.EngineOn && !d.Updated.IsZero() && time.Since(d.Updated) >= 10*time.Minute {
		return "已休眠 " + strings.TrimSuffix(relativeUpdated(d.Updated), "更新")
	}
	if d.ParkBrake != nil && *d.ParkBrake {
		return "已驻车"
	}
	return relativeUpdated(d.Updated)
}

func chip(label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Background(slab), s.BorderWidth(1), s.BorderColor(line), s.Radius(999), s.Padding(6, 10)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.Background(mint))
		ui.Text(label).Style(s.FontSize(13), s.TextColor(ink), s.FontWeight(s.Medium), s.LineHeight(1.15))
	})
}

// homePage follows the official app's scroll choreography: the hero
// (title, range, chips, live WebView car stage) sits behind the
// scrolling sheet; as the sheet rises the hero slowly fades away
// and scrolling back to the top brings the car back, still
// interactive. The fade is a background-colored veil drawn in the
// Go layer over the whole hero, its alpha tracking scroll over
// ~220dp: element opacity never reaches the native WebView layer
// (the car stayed fully visible while the text faded, then had to
// vanish at a hard threshold), but the veil composites over the
// WebView hole, so text and car fade together at the official
// pace. The veil passes touches through, so the car stays
// draggable at rest; the stage only unmounts once the veil is
// fully opaque (see hero). No parallax drift: drift left hero
// text ghosting through the sheet.
func (a *app) homePage() {
	d := a.status
	ui.Box().Style(full, s.MaxWidth(560), s.Background(bg)).Children(func() {
		ui.Column().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0),
			s.Padding(4, 24, 2, 24), s.Background(bg),
		).Children(func() {
			a.hero(d)
		})
		// Fade veil over the hero (text + car stage alike).
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Height(396),
			s.Dynamic(func() s.Attr {
				y := a.homeScroll.Y()
				if y < 0 {
					y = 0
				}
				t := y / 220
				if t > 1 {
					t = 1
				}
				return s.Background(bg.Alpha(t))
			}),
		).PassThrough(true)
		scroll := ui.ScrollView().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0))
		scroll.Scrollbars(false)
		scroll.TrackScroll(a.homeScroll)
		scroll.PullToRefresh(a.refreshing, a.refresh)
		scroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				// Transparent window over the hero; touches fall
				// through to the car stage beneath.
				ui.Box().Style(s.Width(s.Fill), s.Height(366), s.NoShrink(true)).PassThrough(true)
				// Fully opaque sheet, rounded top corners only:
				// nothing of the hero may show through or around it.
				// MinHeight ≥ viewport so the sheet can always
				// scroll fully to the top; otherwise short content
				// leaves a large blank band above quickRow.
				ui.Column().Style(s.Width(s.Fill), s.MinHeight(900), s.Background(bg), s.Padding(8, 24, 32, 24)).Children(func() {
					a.quickRow(d)
					gap(8)
					a.statusCards(d)
				})
			})
		})
	})
}

func (a *app) hero(d z.Status) {
	ui.Row().Style(across, s.Gap(8)).Children(func() {
		ui.Text("ZEEKR").Style(s.FontSize(15), s.TextColor(soft), s.FontWeight(s.Semibold), s.LetterSpacing(2.2), s.LineHeight(1.15))
		ui.Spacer()
		a.iconAction("menu", "车辆管理", func() { a.navigate("account") })
	})
	gap(4)
	ui.Row().Style(s.Align(s.End), s.Gap(5)).Children(func() {
		ui.Text(num(d.Range, "")).Style(s.FontSize(40), s.TextColor(ink), s.FontWeight(s.Medium), s.LetterSpacing(-0.4), s.LineHeight(1.05), s.FontFeatures("tnum"))
		ui.Text("km").Style(s.FontSize(16), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1), s.PaddingBottom(6))
	})
	updated := "尚未查询"
	if !d.Updated.IsZero() {
		updated = "更新于 " + d.Updated.Local().Format("15:04")
	}
	col := soft
	if a.stale {
		col = amber
	}
	gap(2)
	text(updated+" · "+sleepLabel(d)+" · "+flag(d.Locked, "已锁车", "未锁车"), 13, col, s.Regular)
	if a.stale && !a.checked.IsZero() {
		text("刷新失败，当前显示上次查询结果", 13, amber, s.Regular)
	}
	a.notice()
	gap(4)
	// Car stage: live WebView, interactive at rest (drag to orbit,
	// pinch to zoom, double-tap to reset); static frame only as the
	// loading backdrop behind it. The fade veil in homePage covers
	// it gradually as the sheet rises; the stage unmounts only
	// past 240dp, once the veil is fully opaque, so the car never
	// pops out of existence. It returns on the way back up, still
	// under the veil, and is fully revealed at the top.
	ui.Box().Style(s.Width(s.Fill), s.Height(232), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
		ui.DynamicOn(func() bool { return a.homeScroll.Y() <= 240 }, func(show bool) {
			if !show {
				return
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(bg)).AccessHidden(true)
			if a.ensureCar() {
				ui.NativeView(a.car).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Label(a.carLabel())
				a.carMaskOverlay()
			}
		})
	})
}

// quickRow is the home control row: lock / AC / sentry are real
// controls (tap -> confirm bar -> send), window stays read-only
// status. Apple Home style: running/armed (AC, sentry) sit on
// a light-grey capsule with a dark-grey outline icon, off has
// no capsule and a grey icon — no solid black fill, no blue
// (blue means tappable link in iOS language). Locked
// is the normal resting state, so it stays neutral outline;
// only abnormal states (unlocked, window open) warn orange.
func (a *app) quickRow(d z.Status) {
	type item struct {
		icon, label, value, action, confirm, tint string
		active                                    bool
	}
	lockAction, lockConfirm := "lock", "确认锁车？四门将上锁。"
	if d.Locked != nil && *d.Locked {
		lockAction, lockConfirm = "unlock", "确认解锁？四门将解锁。"
	}
	acAction, acConfirm := "ac_on", "确认开启空调？"
	if d.AC != nil && *d.AC {
		acAction, acConfirm = "ac_off", "确认关闭空调？"
	}
	const neutral, warn, activeTint = "#8E8E8E", "#FF9500", "#171A20"
	lockTint := neutral
	if d.Locked != nil && !*d.Locked {
		lockTint = warn
	}
	acTint, acActive := neutral, false
	if d.AC != nil && *d.AC {
		acTint, acActive = activeTint, true
	}
	sentryAction, sentryConfirm := "sentry_on", "确认开启哨兵模式？"
	sentryTint, sentryActive := neutral, false
	if d.Sentry != nil && *d.Sentry {
		sentryAction, sentryConfirm = "sentry_off", "确认关闭哨兵模式？"
		sentryTint, sentryActive = activeTint, true
	}
	windowTint := neutral
	if d.WindowsClosed != nil && !*d.WindowsClosed {
		windowTint = warn
	}
	items := []item{
		{"lock", "车锁", flag(d.Locked, "已锁", "未锁"), lockAction, lockConfirm, lockTint, false},
		{"snow", "空调", flag(d.AC, "已开启", "未开启"), acAction, acConfirm, acTint, acActive},
		{"shield", "哨兵", flag(d.Sentry, "已开启", "未开启"), sentryAction, sentryConfirm, sentryTint, sentryActive},
		{"window", "车窗", flag(d.WindowsClosed, "已关闭", "未关严"), "", "", windowTint, false},
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		for _, it := range items {
			it := it
			tint := it.tint
			col := ui.Column().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Gap(5))
			if it.action != "" {
				col = col.Role(ui.RoleButton).Label(it.label + "，" + it.value).Focusable().Disabled(a.waiting).OnClick(func() {
					a.ctrlConfirm = it.action
					a.ctrlResult = ""
					a.redraw()
				})
			}
			col.Children(func() {
				iconRow := ui.Row().Style(s.Width(52), s.Height(40), s.Align(s.Center), s.Justify(s.Center))
				iconRow.Children(func() {
					// Optical sizing: dense snowflake reads heavier,
					// wide window lighter, at the same box size.
					size := 26
					switch it.icon {
					case "snow":
						size = 24
					case "window":
						size = 28
					case "shield":
						size = 25
					}
					glyphTint(it.icon, size, tint)
				})
				ui.Text(it.label).Style(s.FontSize(13), s.TextColor(ink), s.FontWeight(s.Medium), s.LineHeight(1.2), s.MarginTop(2))
				ui.Text(it.value).Style(s.FontSize(12), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1.2))
			})
		}
	})
	for _, it := range items {
		if it.action != "" && a.ctrlConfirm == it.action {
			gap(12)
			ui.Column().Style(s.Background(slab), s.BorderWidth(1), s.BorderColor(line), s.Radius(4), s.Width(s.Fill), s.Padding(14), s.Gap(10)).Children(func() {
				text(it.confirm, 14, ink, s.Medium)
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(0), s.Grow(1)).Children(func() {
						a.button("取消", false, func() { a.ctrlConfirm = ""; a.redraw() })
					})
					ui.Box().Style(s.Width(0), s.Grow(1)).Children(func() {
						action, label := it.action, it.label
						a.button("确认"+label, true, func() { a.ctrlConfirm = ""; a.sendControl(action, label) })
					})
				})
			})
		}
	}
	if a.ctrlResult != "" {
		gap(10)
		text(a.ctrlResult, 13, soft, s.Regular)
	}
	a.notice()
}

var cardSurface = s.Of(s.Background(well), s.Radius(4))
var cardWidth = s.Of(s.Width(0), s.Grow(1), s.MinWidth(0))
var cardPress = s.Of(s.Pressed(s.Background(line)), s.FocusVisible(s.BorderColor(accent)))

var headingIcons = map[string]string{
	"位置": "pin", "能量管理": "bolt", "哨兵模式": "shield", "行程统计": "gauge",
	"座舱": "thermo", "充电": "plug", "保养": "wrench", "胎压监测": "wheel",
	"门窗": "lock", "座椅与舒适": "seat",
}

func cardHeading(title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		if key := headingIcons[title]; key != "" {
			glyph(key, 18)
		}
		text(title, 16, ink, s.Semibold)
	})
}

func cardValue(label, value string, size float32) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		text(label, 12, soft, s.Regular)
		ui.Text(value).Style(s.Width(s.Fill), s.FontSize(size), s.TextColor(ink), s.FontWeight(s.Medium))
	})
}

func cardField(label, value string) {
	ui.Row().Style(across, s.Gap(6), s.Justify(s.SpaceBetween), s.Wrap(true)).Children(func() {
		text(label, 12, soft, s.Regular)
		text(value, 14, ink, s.Medium)
	})
}

func summaryCard(title string, contents func()) {
	ui.Column().Style(cardSurface, cardWidth, s.Padding(14), s.Gap(8)).Children(func() {
		cardHeading(title)
		contents()
	})
}

// iOS-style inset grouped list: section header + white rounded group + hairline rows.
func section(title string, rows func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Padding(0, 4), s.Align(s.Center), s.Gap(6)).Children(func() {
			if key := headingIcons[title]; key != "" {
				glyph(key, 15)
			}
			text(title, 13, soft, s.Medium)
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(2, 0)).Children(rows)
	})
}

func row(label, value string) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(44), s.Align(s.Center), s.Gap(12)).Children(func() {
		text(label, 15, ink, s.Regular)
		ui.Spacer()
		text(value, 15, soft, s.Regular)
	})
}

func hairline() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(line))
}

type homeCard struct {
	key, title, icon, value, sub, label string
	valueSize                           float32
	valueLines                          int
	progress                            *float64
	isPlace                             bool
	onClick                             func()
}

func (a *app) placeSummary(d z.Status) string {
	if !hasFix(d.Latitude, d.Longitude) {
		return "暂无位置"
	}
	if a.placeName != "" {
		return a.placeName
	}
	if a.looked {
		return "位置未知"
	}
	return "正在查找位置"
}

func chargeCardValue(d z.Status) string {
	if d.Charging != nil && *d.Charging {
		if d.Power != nil {
			return num(d.Power, " kW")
		}
		return "充电中"
	}
	return "—"
}

func (a *app) statusCards(d z.Status) {
	tyreValue := "未知"
	if d.TyreWarning != nil {
		if *d.TyreWarning {
			tyreValue = "有警告"
		} else {
			tyreValue = "正常"
		}
	}
	place := a.placeSummary(d)
	// Sentry lives only in quickRow (control + state); the menu
	// entry is 门窗 so the detail page stays reachable without
	// duplicating the sentry row. Groups keep the list scannable.
	type menu struct {
		key, title, icon, value string
		iconSize                int
		onClick                 func()
	}
	groups := []struct {
		title string
		items []menu
	}{
		{"车辆", []menu{
			{"energy", "能量管理", "bolt", num(d.Battery, "%") + " · " + num(d.Range, " km"), 19, nil},
			{"cabin", "座舱", "thermo", num(d.Cabin, "°C") + " · 空调" + flag(d.AC, "已开启", "已关闭"), 22, nil},
			{"charge", "充电", "plug", chargeText(d.Charging, d.Plugged) + " · 上限 " + num(d.Limit, "%"), 21, nil},
		}},
		{"安全与位置", []menu{
			{"sentry", "门窗", "window", closedSummary(d.DoorsClosed, d.WindowsClosed, d.TrunkClosed, d.HoodClosed), 20, nil},
			{"", "位置", "pin", place, 20, a.openMap},
		}},
		{"记录", []menu{
			{"trip", "行程统计", "gauge", "本月 " + num(d.MonthMileage, " km"), 20, nil},
			{"tyre", "胎压监测", "wheel", tyreValue, 20, nil},
			{"service", "保养", "wrench", num(d.ServiceDays, " 天"), 19, nil},
		}},
	}
	for gi, g := range groups {
		if gi == 0 {
			gap(20)
		} else {
			// Elastic group spacing: absorbs the sheet's
			// MinHeight slack so it distributes between
			// groups instead of pooling as bottom blank;
			// shrinks back when the confirm bar expands.
			ui.Box().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(26))
		}
		ui.Text(g.title).Style(s.FontSize(12), s.TextColor(soft), s.FontWeight(s.Medium), s.LetterSpacing(0.6), s.LineHeight(1.2))
		gap(6)
		hairline()
		for _, it := range g.items {
			it := it
			onClick := it.onClick
			if onClick == nil {
				key := it.key
				onClick = func() { a.navigate("detail:" + key) }
			}
			ui.Row().Style(s.Width(s.Fill), s.MinHeight(72), s.Align(s.Center), s.Gap(14), s.Padding(6, 0), cardPress).
				Role(ui.RoleButton).Label(it.title + "，" + it.value).Focusable().OnClick(onClick).Children(func() {
				ui.Row().Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					glyphTint(it.icon, it.iconSize, "#393C41")
				})
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(it.title).Style(s.FontSize(15), s.TextColor(ink), s.FontWeight(s.Medium), s.LineHeight(1.25), s.LetterSpacing(0.1))
					ui.Text(it.value).Style(s.FontSize(13), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1.3), s.MaxLines(1), s.FontFeatures("tnum"))
				})
				glyphTint("chevron-right", 16, "#D0D1D2")
			})
			hairline()
		}
	}
}

func (a *app) card(c homeCard) {
	label := c.label
	if label == "" {
		label = c.title + "，查看详情"
	}
	onClick := c.onClick
	if onClick == nil {
		key := c.key
		onClick = func() { a.navigate("detail:" + key) }
	}
	if c.isPlace {
		a.placeCard(c, label, onClick)
		return
	}
	size := c.valueSize
	if size == 0 {
		size = 24
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(slab), s.Radius(22), s.BorderWidth(1), s.BorderColor(line), s.Padding(18), cardPress).
		Role(ui.RoleButton).Label(label).Focusable().OnClick(onClick).Children(func() {
		ui.Row().Style(across, s.Gap(6)).Children(func() {
			glyphTint(c.icon, 17, grey)
			ui.Text(c.title).Style(s.FontSize(14), s.TextColor(soft), s.FontWeight(s.Medium), s.LineHeight(1.15))
			ui.Spacer()
			glyphTint("chevron-right", 15, "#C7C7CC")
		})
		gap(14)
		// tnum: digits share one width, so values don't jitter as
		// they change and mixed CJK/Latin lines keep one baseline.
		valueStyle := s.Of(s.Width(s.Fill), s.FontSize(size), s.TextColor(ink), s.FontWeight(s.Semibold), s.LineHeight(1.08), s.FontFeatures("tnum"))
		if c.valueLines > 0 {
			valueStyle = s.Of(valueStyle, s.MaxLines(c.valueLines))
		}
		ui.Text(c.value).Style(valueStyle)
		gap(5)
		ui.Text(c.sub).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1.38), s.FontFeatures("tnum"))
		if c.progress != nil {
			gap(10)
			ui.Row().Style(s.Width(s.Fill), s.Height(4), s.Radius(999), s.Background(well)).Children(func() {
				ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(min(100., max(0., *c.progress))))), s.Background(mint), s.Radius(999))
			})
		}
	})
}

// Official-style place card: place name on top, a real Amap static-map
// preview below (faint road lines + grey arrow only as the offline
// fallback). No button row: the whole card opens the map.
func (a *app) placeCard(c homeCard, label string, onClick func()) {
	road := s.Hex("#E5E5EA")
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(slab), s.Radius(22), s.BorderWidth(1), s.BorderColor(line), s.Padding(16), cardPress).
		Role(ui.RoleButton).Label(label).Focusable().OnClick(onClick).Children(func() {
		ui.Text(c.value).Style(s.Width(s.Fill), s.FontSize(15), s.TextColor(ink), s.FontWeight(s.Medium), s.LineHeight(1.25), s.MaxLines(1))
		gap(6)
		ui.Box().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(86), s.Radius(12), s.Overflow(s.Clip)).Children(func() {
			if a.mapBmp != nil {
				ui.Image(a.mapBmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).AccessHidden(true)
				return
			}
			// Fallback while the preview loads / if it fails: faint road
			// network with an grey navigation arrow.
			ui.Box().Style(s.Position(s.Absolute), s.Left(-10), s.Right(-10), s.Top(16), s.Height(1.5), s.Background(road), s.Rotate(-8))
			ui.Box().Style(s.Position(s.Absolute), s.Left(-10), s.Right(-10), s.Top(64), s.Height(1.5), s.Background(road), s.Rotate(5))
			ui.Box().Style(s.Position(s.Absolute), s.Left(28), s.Top(-8), s.Bottom(-8), s.Width(1.5), s.Background(road), s.Rotate(14))
			ui.Box().Style(s.Position(s.Absolute), s.Right(24), s.Top(-8), s.Bottom(-8), s.Width(1.5), s.Background(road), s.Rotate(-18))
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).Children(func() {
				ui.Row().Style(full, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Row().Style(s.Width(38), s.Height(38), s.Radius(999), s.Background(well), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						glyphTint("navigation", 17, grey)
					})
				})
			})
		})
	})
}

var detailTitles = map[string]string{
	"energy": "能量管理", "trip": "行程统计", "cabin": "座舱", "charge": "充电",
	"sentry": "哨兵模式", "tyre": "胎压监测", "service": "保养",
}

func (a *app) detailPage(key string) {
	d := a.status
	ui.Row().Style(across, s.Gap(12)).Children(func() {
		a.iconAction("chevron-left", "返回", func() { a.navigate("home") })
		text(detailTitles[key], 20, ink, s.Semibold)
	})
	gap(20)
	ui.Column().Style(s.Width(s.Fill), s.Gap(22)).Children(func() {
		switch key {
		case "energy":
			section("能量管理", func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Row().Style(s.Align(s.End), s.Gap(3)).Children(func() {
							text(num(d.Battery, ""), 36, ink, s.Semibold)
							text("%", 17, soft, s.Regular)
						})
						text("剩余电量 · "+num(d.Range, " km"), 13, soft, s.Regular)
					})
					ui.Spacer()
					ui.Column().Style(s.Width(110), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Radius(999), s.Background(line)).Children(func() {
							if d.Battery != nil {
								ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(min(100., max(0., *d.Battery))))), s.Background(mint), s.Radius(999))
							}
						})
						text("充电上限 "+num(d.Limit, "%"), 12, soft, s.Regular)
					})
				})
				hairline()
				row("平均电耗", num(d.Consumption, " kWh/100 km"))
				hairline()
				row("充电状态", chargeText(d.Charging, d.Plugged))
			})
		case "trip":
			section("行程统计", func() {
				row("本月里程", num(d.MonthMileage, " km"))
				hairline()
				row("本月平均电耗", num(d.MonthAvgEC, " kWh/100 km"))
				hairline()
				row("小计里程 1", num(d.Trip1, " km"))
				hairline()
				row("小计里程 2", num(d.Trip2, " km"))
				hairline()
				row("总里程", num(d.Odometer, " km"))
			})
		case "cabin":
			section("座舱", func() {
				row("车内温度", num(d.Cabin, "°C"))
				hairline()
				row("车外温度", num(d.Outside, "°C"))
				hairline()
				row("车外湿度", num(d.Humidity, "%"))
				hairline()
				row("PM2.5", num(d.PM25, " μg/m³"))
				hairline()
				row("空调", flag(d.AC, "已开启", "已关闭"))
				hairline()
				row("目标温度", num(d.TargetTemp, "°C"))
			})
			a.detailCard("座椅与舒适", "seat", comfortSummary(d), [][2]string{
				{"主驾座椅加热", level(d.SeatHeatFL)}, {"副驾座椅加热", level(d.SeatHeatFR)},
				{"左后座椅加热", level(d.SeatHeatRL)}, {"右后座椅加热", level(d.SeatHeatRR)},
				{"主驾座椅通风", level(d.SeatVentFL)}, {"副驾座椅通风", level(d.SeatVentFR)},
				{"方向盘加热", flag(d.SteeringHeat, "已开启", "已关闭")},
				{"除雾", flag(d.Defrost, "已开启", "已关闭")},
				{"当前车速", num(d.Speed, " km/h")},
			})
		case "charge":
			section("充电", func() {
				row("充电状态", chargeText(d.Charging, d.Plugged))
				hairline()
				row("充电上限", num(d.Limit, "%"))
				hairline()
				row("充电功率", num(d.Power, " kW"))
				hairline()
				row("电压 / 电流", num(d.ChargeVoltage, " V")+" / "+num(d.ChargeCurrent, " A"))
				hairline()
				row("预计剩余", num(d.Minutes, " 分钟"))
				hairline()
				row("充电口盖", flag(d.ChargeLidClosed, "已关闭", "未关闭"))
				hairline()
				row("上次充电", num(d.LastChargeKWh, " kWh"))
				hairline()
				row("上次充电时长", num(d.LastChargeMinutes, " 分钟"))
				hairline()
				row("上次充电时间", chargeTimeText(d.LastChargeTime))
			})
			diagSection(d.Diag)
		case "sentry":
			section("哨兵模式", func() {
				row("哨兵", flag(d.Sentry, "已开启", "未开启"))
				hairline()
				row("驻车制动", flag(d.ParkBrake, "已拉起", "已释放"))
				hairline()
				row("动力状态", flag(d.EngineOn, "已启动", "已熄火"))
				hairline()
				row("充电口盖", flag(d.ChargeLidClosed, "已关闭", "未关闭"))
			})
			diagSection(d.Diag)
			section("门窗", func() {
				row("四门", flag(d.DoorsClosed, "已关闭", "有门未关"))
				hairline()
				row("车窗", flag(d.WindowsClosed, "已关闭", "有窗未关"))
				hairline()
				row("后备厢", flag(d.TrunkClosed, "已关闭", "未关闭"))
				hairline()
				row("前机盖", flag(d.HoodClosed, "已关闭", "未关闭"))
				hairline()
				row("左前窗开度", num(d.WindowPosFL, "%"))
				hairline()
				row("右前窗开度", num(d.WindowPosFR, "%"))
				hairline()
				row("左后窗开度", num(d.WindowPosRL, "%"))
				hairline()
				row("右后窗开度", num(d.WindowPosRR, "%"))
			})
		case "tyre":
			summary := "未知"
			if d.TyreWarning != nil {
				if *d.TyreWarning {
					summary = "有轮胎警告"
				} else {
					summary = "正常"
				}
			}
			section("胎压监测", func() {
				row("状态", summary)
				hairline()
				row("左前", wheel(d.PressureFL, d.TempFL))
				hairline()
				row("右前", wheel(d.PressureFR, d.TempFR))
				hairline()
				row("左后", wheel(d.PressureRL, d.TempRL))
				hairline()
				row("右后", wheel(d.PressureRR, d.TempRR))
			})
		case "service":
			section("保养", func() {
				row("距下次保养", num(d.ServiceDays, " 天"))
				hairline()
				row("剩余里程", num(d.ServiceKM, " km"))
				hairline()
				row("12V 电瓶", num(d.AuxVoltage, " V")+" · 电量 "+num(d.AuxSOC, "%"))
				if d.ServiceWarning != nil && *d.ServiceWarning {
					hairline()
					row("保养提醒", "需尽快保养")
				}
			})
		}
	})
}

// showDiag gates the interface-diagnostics section on the charge and
// sentry pages. Data paths confirmed on device, so off by default;
// flip to true (and DIAG_ENABLED in vehicle.py) to bring it back.
const showDiag = false

// diagSection shows key-only probe results for the SMS-channel data
// candidates, so a screenshot can report which interface answered.
func diagSection(diag string) {
	if !showDiag || diag == "" {
		return
	}
	section("接口诊断（截图回报）", func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 0), s.Gap(4)).Children(func() {
			for _, line := range strings.Split(diag, "\n") {
				ui.Text(line).Style(s.FontSize(11), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1.3))
			}
		})
	})
}

func chargeTimeText(v string) string {
	if v == "" {
		return "—"
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.Local().Format("1月2日 15:04")
	}
	return v
}

func level(v *float64) string {
	if v == nil {
		return "未知"
	}
	if *v <= 0 {
		return "已关闭"
	}
	return num(v, " 档")
}

func comfortSummary(d z.Status) string {
	for _, v := range []*float64{d.SeatHeatFL, d.SeatHeatFR, d.SeatHeatRL, d.SeatHeatRR, d.SeatVentFL, d.SeatVentFR} {
		if v != nil && *v > 0 {
			return "有功能开启"
		}
	}
	if d.SteeringHeat != nil && *d.SteeringHeat {
		return "有功能开启"
	}
	return "全部关闭"
}

func (a *app) locationRows(d z.Status) {
	fix := hasFix(d.Latitude, d.Longitude)
	summary := "暂无位置"
	if fix {
		summary = a.placeName
		if summary == "" {
			summary = "正在查找位置"
			if a.looked {
				summary = "位置未知"
			}
		}
	}
	r := ui.Row().Style(s.Width(s.Fill), s.MinHeight(52), s.Align(s.Center), s.Gap(12))
	if fix {
		r.Role(ui.RoleButton).Label("车辆位置，" + summary + "，查看地图").Focusable().OnClick(a.openMap)
	}
	r.Children(func() {
		ui.Text(summary).Style(s.Width(0), s.Grow(1), s.FontSize(15), s.TextColor(ink), s.FontWeight(s.Regular))
		if fix {
			text("查看地图", 15, accent, s.Regular)
		}
	})
}

func (a *app) openMap() {
	if !hasFix(a.status.Latitude, a.status.Longitude) {
		a.message.Set("这次上报没有车辆位置")
		return
	}
	a.navigate("map")
}

// mapAction is the official map card's icon-over-label button.
func (a *app) mapAction(key, label string, fn func()) {
	ui.Column().Style(s.Width(52), s.Align(s.Center), s.Gap(4), s.Padding(4, 0), s.Radius(12), cardPress).
		Role(ui.RoleButton).Label(label).Focusable().OnClick(fn).Children(func() {
		glyphTint(key, 22, "#007AFF")
		ui.Text(label).Style(s.FontSize(12), s.TextColor(accent), s.FontWeight(s.Medium), s.LineHeight(1.15))
	})
}

func (a *app) showCar(lat, lon float64) {
	if a.place != nil {
		a.place.Show(lat, lon, func(place string) {
			if place != "" && a.placeName == "" {
				a.placeName = place
				a.redraw()
			}
		})
	}
}

func (a *app) mapPage() {
	d := a.status
	if !hasFix(d.Latitude, d.Longitude) {
		ui.Column().Style(full, s.Padding(12, 16, 16, 16), s.Gap(12)).Children(func() {
			a.iconAction("chevron-left", "返回", func() { a.closeMap(); a.navigate("home") })
			text("这次上报没有车辆位置", 14, soft, s.Regular)
		})
		return
	}
	lat, lon := mapPoint(*d.Latitude, *d.Longitude, d.CoordSystem)
	if a.place == nil {
		m, err := phone.NewPlaceMap()
		if err != nil {
			ui.Column().Style(full, s.Padding(12, 16, 16, 16), s.Gap(12)).Children(func() {
				a.iconAction("chevron-left", "返回", func() { a.closeMap(); a.navigate("home") })
				text("地图暂时打不开", 14, amber, s.Regular)
			})
			return
		}
		a.place = m
	}
	// Full-screen map with floating controls, like the official app:
	// back circle top-left, white place card along the bottom.
	ui.Box().Style(full).Children(func() {
		ui.NativeView(a.place).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Label("车辆位置地图")
		ui.Row().Style(s.Position(s.Absolute), s.Left(16), s.Top(12)).Children(func() {
			a.iconAction("chevron-left", "返回", func() { a.closeMap(); a.navigate("home") })
		})
		ui.Column().Style(s.Position(s.Absolute), s.Left(16), s.Right(16), s.Bottom(20),
			s.Background(slab), s.Radius(12),
			s.Padding(18), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
					title := a.placeName
					if title == "" {
						title = "车辆位置"
					}
					ui.Text(title).Style(s.Width(s.Fill), s.FontSize(17), s.TextColor(ink), s.FontWeight(s.Semibold), s.LineHeight(1.25), s.MaxLines(2))
					sub := a.placeAddress
					if sub == "" || sub == title {
						sub = "车辆所在位置"
					}
					if a.placeName == "" {
						sub = "车辆所在位置 · 正在查找地址"
					}
					ui.Text(sub).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(soft), s.FontWeight(s.Regular), s.LineHeight(1.35), s.MaxLines(2))
					if msg := a.message.Get(); msg != "" {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(amber), s.FontWeight(s.Regular), s.LineHeight(1.35))
					}
				})
				a.mapAction("navigation", "导航", func() {
					// GCJ-02 point, matching the map tiles; callnative hands
					// off to the Amap app when installed, web map otherwise.
					u := fmt.Sprintf("https://uri.amap.com/navigation?to=%f,%f,%s&mode=car&coordinate=gaode&callnative=1",
						lon, lat, url.QueryEscape("车辆位置"))
					if err := mygo.Shell.OpenExternal(u); err != nil {
						a.message.Set("导航暂时打不开")
						a.redraw()
					}
				})
				a.mapAction("locate", "寻车", func() { a.showCar(lat, lon) })
			})
			a.parkingPics()
		})
	})
	ui.Current().Post(func() { a.showCar(lat, lon) })
}

var picOrder = []string{"俯视", "前视", "后视", "左视", "右视"}

func picLabel(d z.Status, i int) string {
	if i < len(d.SentryPicLabels) && d.SentryPicLabels[i] != "" {
		return d.SentryPicLabels[i]
	}
	if i < len(picOrder) {
		return picOrder[i]
	}
	return "视角"
}

// picTimeText formats epoch ms/s or ISO stamps like the official
// card ("2026/12/28 19:57"); unparseable values pass through.
func picTimeText(v string) string {
	if v == "" {
		return ""
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
		if n > 1e12 {
			n /= 1000
		}
		if n > 1e9 {
			return time.Unix(n, 0).Local().Format("2006/01/02 15:04")
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if ts, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return ts.Local().Format("2006/01/02 15:04")
		}
	}
	return v
}

// parkingPics is the official-style strip inside the location card:
// five views side by side, tap one for a full-screen preview.
func (a *app) parkingPics() {
	d := a.status
	hairline()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		text("车辆停泊图片", 15, ink, s.Semibold)
		ui.Spacer()
		if ts := picTimeText(d.SentryPicTime); ts != "" {
			text("数据更新 "+ts, 12, soft, s.Regular)
		}
	})
	if len(d.SentryPics) == 0 {
		text("暂无驻车图片", 13, soft, s.Regular)
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		for i, url := range d.SentryPics {
			if i >= 5 {
				break
			}
			i, url := i, url
			label := picLabel(d, i)
			ui.Box().Style(s.Width(0), s.Grow(1), s.Height(64), s.Radius(10),
				s.Background(well), s.Overflow(s.Clip)).
				Role(ui.RoleButton).Label(label + "驻车图片，放大预览").Focusable().
				OnClick(func() { a.picPreview = i; a.navigate("pic") }).
				Children(func() {
					if bmp := a.sentryBmps[url]; bmp != nil {
						ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).AccessHidden(true)
					}
					ui.Row().Style(s.Position(s.Absolute), s.Left(4), s.Top(4),
						s.Background(s.Hex("#66000000")), s.Radius(6), s.Padding(2, 6)).Children(func() {
						text(label, 11, slab, s.Medium)
					})
				})
		}
	})
}

// picPage is the full-screen parking-photo preview; swipe left/right
// switches among the five views, tap (or back) returns to the map.
func (a *app) picPage() {
	d := a.status
	if a.picPreview < 0 || a.picPreview >= len(d.SentryPics) {
		a.navigate("map")
		return
	}
	i := a.picPreview
	n := len(d.SentryPics)
	if n > 5 {
		n = 5
	}
	ui.Box().Style(full, s.Background(s.Hex("#000000"))).
		Role(ui.RoleButton).Label("关闭预览，左右滑动切换视角").Focusable().
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				a.picSwipeX = ev.X
				a.picSwiped = false
			case ui.PointerRelease:
				dx := ev.X - a.picSwipeX
				if dx < -48 && a.picPreview < n-1 {
					a.picPreview++
					a.picSwiped = true
					a.redraw()
				} else if dx > 48 && a.picPreview > 0 {
					a.picPreview--
					a.picSwiped = true
					a.redraw()
				}
			}
		}).
		OnClick(func() {
			if a.picSwiped {
				a.picSwiped = false
				return
			}
			a.navigate("map")
		}).Children(func() {
		// Tesla-style immersive preview: the photo itself is the
		// page. Full-bleed edge to edge on pure black, no inset
		// card, no rounded frame, no grey mat — chrome is reduced
		// to a bare chevron, one quiet line of text, and dots.
		if bmp := a.sentryBmps[d.SentryPics[i]]; bmp != nil {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Position(s.Absolute),
				s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).AccessHidden(true)
		} else {
			ui.Column().Style(full, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				text("图片加载中…", 14, s.Hex("#8E8E93"), s.Regular)
			})
		}
		ui.Row().Style(s.Position(s.Absolute), s.Left(8), s.Right(16), s.Top(10), s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Height(40), s.Width(40),
				s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleButton).Label("返回").Focusable().
				OnClick(func() { a.navigate("map") }).Children(func() { glyphTint("chevron-left", 20, "#FFFFFF") })
			text(picLabel(d, i), 14, s.Hex("#FFFFFF"), s.Medium)
			if ts := picTimeText(d.SentryPicTime); ts != "" {
				text("  ·  "+ts, 12, s.Hex("#AEAEB2"), s.Regular)
			}
		})
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(18),
			s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
			for j := 0; j < n; j++ {
				c := s.Hex("#3A3A3C")
				if j == i {
					c = s.Hex("#FFFFFF")
				}
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(c))
			}
		})
	})
}

// modelPage is the full-screen interactive 3D stage. Nothing scrolls
// here, so the WebView surface has no scroll compositing to fight:
// drag sideways to orbit, pinch to zoom, double-tap to reset.
func (a *app) ensureCar() bool {
	if a.car != nil {
		return true
	}
	stage, err := phone.NewCarStage()
	if err != nil {
		return false
	}
	a.car = stage
	a.armCarMask()
	return true
}

// armCarMask lifts the loading cover once, a few seconds
// after the stage is created (model fetch/parse/first frame).
// Guarded so renders never spawn extra timers; removal goes
// through the signal only, never a full redraw, so the native
// stage is not remounted.
func (a *app) armCarMask() {
	if a.carMaskArmed {
		return
	}
	a.carMaskArmed = true
	c := ui.Current()
	go func() {
		time.Sleep(4 * time.Second)
		c.Post(func() { a.carMask.Set(false) })
	}()
}

// carMaskOverlay is the opaque white cover + loading text drawn
// in the Go layer over the WebView stage while the model loads.
// No static car frame: swapping a still image for the live model
// read as jitter. PassThrough keeps orbit touches reaching the
// stage.
func (a *app) carMaskOverlay() {
	ui.Dynamic(func() {
		if !a.carMask.Get() {
			return
		}
		ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).AccessHidden(true).Children(func() {
			text("正在加载车模", 13, soft, s.Regular)
		})
	})
}

// carModelName is the current vehicle's series (e.g. 001 / 7X).
func (a *app) carModelName() string {
	if len(a.vehicles) == 0 || a.index >= len(a.vehicles) {
		return ""
	}
	return a.vehicles[a.index].Model
}

func (a *app) is7X() bool {
	m := strings.ToUpper(a.carModelName())
	return strings.Contains(m, "7X")
}

func (a *app) carLabel() string {
	if a.is7X() {
		return "极氪 7X，拖动旋转车模，双指缩放，双击复位"
	}
	return "极氪 001，拖动旋转车模，双指缩放，双击复位"
}

func (a *app) modelHint() string {
	if a.is7X() {
		return "极氪 7X · "
	}
	return ""
}

func (a *app) modelPage() {
	if a.car == nil {
		stage, err := phone.NewCarStage()
		if err != nil {
			ui.Column().Style(full, s.Padding(12, 16, 16, 16), s.Gap(12)).Children(func() {
				a.iconAction("chevron-left", "返回", func() { a.navigate("home") })
				text("车模暂时打不开", 14, amber, s.Regular)
			})
			return
		}
		a.car = stage
		a.armCarMask()
	}
	ui.Box().Style(full, s.Background(bg)).Children(func() {
		ui.NativeView(a.car).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Label("3D 车模，拖动旋转，双指缩放，双击复位")
		a.carMaskOverlay()
		ui.Row().Style(s.Position(s.Absolute), s.Left(16), s.Top(12)).Children(func() {
			a.iconAction("chevron-left", "返回", func() { a.navigate("home") })
		})
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(24), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(s.Background(well), s.Radius(999), s.Padding(5, 12)).Children(func() {
				ui.Text(a.modelHint()).Style(s.FontSize(12), s.TextColor(soft), s.FontWeight(s.Medium), s.LineHeight(1.15))
				if a.is7X() {
					ui.Text("导入 7X 车模").Style(s.FontSize(12), s.TextColor(ink), s.FontWeight(s.Medium)).OnClick(func() { a.car.ImportModel() })
				}
				ui.Text("拖动旋转 · 双指缩放 · 双击复位").Style(s.FontSize(12), s.TextColor(soft), s.FontWeight(s.Medium), s.LineHeight(1.15))
			})
		})
	})
}

func (a *app) closeMap() {
	if a.place != nil {
		a.place.Close()
		a.place = nil
	}
}
func chargeText(charging, plugged *bool) string {
	if charging != nil && *charging {
		if plugged != nil && !*plugged {
			return "状态待确认"
		}
		return "充电中"
	}
	if plugged != nil && !*plugged {
		return "未插枪"
	}
	if plugged != nil && *plugged {
		if charging != nil {
			return "已插枪 · 未充电"
		}
		return "已插枪"
	}
	return flag(charging, "充电中", "未充电")
}
func wheel(pressure, temp *float64) string {
	return num(pressure, " kPa") + "    /    " + num(temp, "°C")
}
func closedSummary(values ...*bool) string {
	missing := false
	for _, v := range values {
		if v == nil {
			missing = true
		} else if !*v {
			return "未完全关闭"
		}
	}
	if missing {
		return "待确认"
	}
	return "全部关闭"
}
func battery(v *float64) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(38), s.Height(17), s.Padding(2), s.Radius(4), s.BorderWidth(1), s.BorderColor(soft)).Children(func() {
			if v != nil {
				col := mint
				if *v < 20 {
					col = amber
				}
				ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(min(100., max(0., *v))))), s.Background(col), s.Radius(2))
			}
		})
		ui.Box().Style(s.Width(2), s.Height(7), s.Background(soft))
	})
}

// Icon paths from Lucide (github.com/lucide-icons/lucide, ISC license).
var paths = map[string]string{
	"lock":          `<rect width="18" height="11" x="3" y="11" rx="2" ry="2" /> <path d="M7 11V7a5 5 0 0 1 10 0v4" />`,
	"window":        `<rect x="2" y="4" width="20" height="16" rx="2" /> <path d="M14 4v4" /> <path d="M18 4v4" /> <path d="M2 8h20" />`,
	"trunk":         `<path d="m21 8-2 2-1.5-3.7A2 2 0 0 0 15.646 5H8.4a2 2 0 0 0-1.903 1.257L5 10 3 8" /> <path d="M7 14h.01" /> <path d="M17 14h.01" /> <rect width="18" height="8" x="3" y="10" rx="2" /> <path d="M5 18v2" /> <path d="M19 18v2" />`,
	"bolt":          `<path d="M15.914 4a1.5 1.5 0 0 0-2.474-1.561l-9 9A1.5 1.5 0 0 0 5.5 14h4.002a.5.5 0 0 1 .471.666L8.086 20a1.5 1.5 0 0 0 2.475 1.56l9-9A1.5 1.5 0 0 0 18.5 10h-3.997a.5.5 0 0 1-.472-.667z" />`,
	"eye":           `<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" /> <circle cx="12" cy="12" r="3" />`,
	"wheel":         `<path d="M15.6 2.7a10 10 0 1 0 5.7 5.7" /> <circle cx="12" cy="12" r="2" /> <path d="M13.4 10.6 19 5" />`,
	"seat":          `<path d="M12 3q1 4 4 6.5t3 5.5a1 1 0 0 1-14 0 5 5 0 0 1 1-3 1 1 0 0 0 5 0c0-2-1.5-3-1.5-5q0-2 2.5-4" />`,
	"pin":           `<path d="M20 10c0 4.993-5.539 10.193-7.399 11.799a1 1 0 0 1-1.202 0C9.539 20.193 4 14.993 4 10a8 8 0 0 1 16 0" /> <circle cx="12" cy="10" r="3" />`,
	"gauge":         `<path d="m12 14 4-4" /> <path d="M3.34 19a10 10 0 1 1 17.32 0" />`,
	"wrench":        `<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.106-3.105c.32-.322.863-.22.983.218a6 6 0 0 1-8.259 7.057l-7.91 7.91a1 1 0 0 1-2.999-3l7.91-7.91a6 6 0 0 1 7.057-8.259c.438.12.54.662.219.984z" />`,
	"thermo":        `<path d="M14 4v10.54a4 4 0 1 1-4 0V4a2 2 0 0 1 4 0" />`,
	"shield":        `<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" /> <path d="m9 12 2 2 4-4" />`,
	"route":         `<path d="M9 5h8.5a1 1 0 0 1 0 7h-11a1 1 0 0 0 0 7H15" /> <circle cx="18" cy="19" r="3" /> <circle cx="6" cy="5" r="3" />`,
	"battery":       `<path d="M10 14v-4" /> <path d="M22 14v-4" /> <path d="M6 14v-4" /> <rect x="2" y="6" width="16" height="12" rx="2" />`,
	"plug":          `<path d="M6.3 20.3a2.4 2.4 0 0 0 3.4 0L12 18l-6-6-2.3 2.3a2.4 2.4 0 0 0 0 3.4Z" /> <path d="m2 22 3-3" /> <path d="M7.5 13.5 10 11" /> <path d="M10.5 16.5 13 14" /> <path d="m18 3-4 4h6l-4 4" />`,
	"menu":          `<path d="M4 5h16" /> <path d="M4 12h16" /> <path d="M4 19h16" />`,
	"wind":          `<path d="M12.8 19.6A2 2 0 1 0 14 16H2" /> <path d="M17.5 8a2.5 2.5 0 1 1 2 4H2" /> <path d="M9.8 4.4A2 2 0 1 1 11 8H2" />`,
	"refresh":       `<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" /> <path d="M21 3v5h-5" /> <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" /> <path d="M8 16H3v5" />`,
	"snow":          `<path d="m10 20-1.25-2.5L6 18" /> <path d="M10 4 8.75 6.5 6 6" /> <path d="m14 20 1.25-2.5L18 18" /> <path d="m14 4 1.25 2.5L18 6" /> <path d="m17 21-3-6h-4" /> <path d="m17 3-3 6 1.5 3" /> <path d="M2 12h6.5L10 9" /> <path d="m20 10-1.5 2 1.5 2" /> <path d="M22 12h-6.5L14 15" /> <path d="m4 10 1.5 2L4 14" /> <path d="m7 21 3-6-1.5-3" /> <path d="m7 3 3 6h4" />`,
	"drop":          `<path d="M7 16.3c2.2 0 4-1.83 4-4.05 0-1.16-.57-2.26-1.71-3.19S7.29 6.75 7 5.3c-.29 1.45-1.14 2.84-2.29 3.76S3 11.1 3 12.25c0 2.22 1.8 4.05 4 4.05" /> <path d="M12.56 6.6A11 11 0 0 0 14 3.02c.5 2.5 2 4.9 4 6.5s3 3.5 3 5.5a6.98 6.98 0 0 1-11.91 4.97" />`,
	"car":           `<path d="M19 17h2c.6 0 1-.4 1-1v-3c0-.9-.7-1.7-1.5-1.9C18.7 10.6 16 10 16 10s-1.3-1.4-2.2-2.3c-.5-.4-1.1-.7-1.8-.7H5c-.6 0-1.1.4-1.4.9l-1.4 2.9A3.7 3.7 0 0 0 2 12v4c0 .6.4 1 1 1h2" /> <circle cx="7" cy="17" r="2" /> <path d="M9 17h6" /> <circle cx="17" cy="17" r="2" />`,
	"navigation":    `<polygon points="3 11 22 2 13 21 11 13 3 11" />`,
	"locate":        `<line x1="2" x2="5" y1="12" y2="12" /> <line x1="19" x2="22" y1="12" y2="12" /> <line x1="12" x2="12" y1="2" y2="5" /> <line x1="12" x2="12" y1="19" y2="22" /> <circle cx="12" cy="12" r="7" /> <circle cx="12" cy="12" r="3" />`,
	"chevron-left":  `<path d="m15 18-6-6 6-6" />`,
	"chevron-right": `<path d="m9 18 6-6-6-6" />`,
	"more":          `<path d="m6 9 6 6 6-6" />`,
	"less":          `<path d="m18 15-6-6-6 6" />`,
}
var icons = map[string]*ui.SVG{}

func glyph(key string, size int) { glyphTint(key, size, "#1C1C1E") }

func glyphTint(key string, size int, stroke string) {
	cacheKey := key + stroke
	if icons[cacheKey] == nil {
		icons[cacheKey], _ = ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="` + stroke + `" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round">` + paths[key] + `</svg>`))
	}
	ui.Image(icons[cacheKey]).Style(s.Width(size), s.Height(size), s.NoShrink(true)).AccessHidden(true)
}

func (a *app) detailCard(title, key, summary string, details [][2]string) {
	open := ui.NewSignal(a.expanded == key)
	ui.Column().Style(cardSurface, s.Width(s.Fill)).Children(func() {
		ui.Row().Style(across, cardPress, s.Radius(24), s.MinHeight(56), s.Padding(8, 14), s.Gap(8)).
			Role(ui.RoleButton).Label(title + "，" + summary).Expanded(open.Get).Focusable().OnClick(func() {
			open.Set(!open.Peek())
			if open.Peek() {
				a.expanded = key
			} else if a.expanded == key {
				a.expanded = ""
			}
		}).Children(func() {
			glyph(key, 18)
			cardHeading(title)
			ui.Spacer()
			col := soft
			if summary == "未完全关闭" {
				col = amber
			}
			text(summary, 13, col, s.Regular)
			ui.Dynamic(func() {
				if open.Get() {
					glyph("less", 18)
				} else {
					glyph("more", 18)
				}
			})
		})
		ui.Show(open.Get, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 14, 14), s.Gap(8)).Children(func() {
				for _, pair := range details {
					ui.Row().Style(across, s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
						text(pair[0], 13, soft, s.Regular)
						text(pair[1], 14, ink, s.Medium)
					})
				}
			})
		})
	})
}
