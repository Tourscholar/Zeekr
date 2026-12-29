package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"zeekrlite/internal/phone"
	z "zeekrlite/internal/zeekr"
)

const sessionKey = "owner-v1"

type app struct {
	client *z.Client
	place  phone.PlaceMap
	// car is the live 3D stage (WebView) in the fixed home hero,
	// reused by the full-screen model page.
	car phone.CarStage
	// carMask covers the WebView stage with a white loading cover
	// until the model has had time to load: the native WebView
	// surface is opaque black from creation until its first
	// frame, and no page/host background reaches it. The Go
	// layer composites over the WebView hole (same mechanism as
	// the scroll fade veil), so an opaque Go overlay is the
	// only reliable cover. Signal-driven so removing it does
	// not redraw/remount the stage.
	carMask                    *ui.Signal[bool]
	carMaskArmed               bool
	carSeq                     int
	carDownloading             bool
	viewID                     *ui.Signal[int]
	phone, code, message, busy *ui.Signal[string]
	cooldown                   *ui.Signal[int]
	refreshing                 *ui.Signal[bool]
	codeStep                   *ui.Signal[bool]
	// homeScroll outlives the home ScrollView so returning from a
	// detail page restores where the dashboard was left; pageScroll
	// serves every other page and resets on entry.
	homeScroll, pageScroll   *ui.ScrollState
	vehicles                 []z.Vehicle
	index                    int
	status                   z.Status
	page, expanded, warning  string
	placeName                string
	placeAddress             string
	mapCache                 staticMapCache
	mapBmp                   *ui.Bitmap
	sentryBmps               map[string]*ui.Bitmap
	sentryFetching           map[string]bool
	picPreview               int
	picSwipeX                float32
	picSwiped                bool
	looking, looked, booting bool
	stale                    bool
	checked                  time.Time
	result                   string
	// flashConfirm arms the one-shot flash-lights probe; flashResult
	// holds the gateway code/msg for screenshot reporting.
	flashConfirm bool
	flashResult  string
	// ctrlConfirm arms one formal control action from the home
	// quick row (flash/lock/unlock/ac_on/ac_off); ctrlResult holds
	// the gateway reply for display under the row.
	ctrlConfirm string
	ctrlResult  string
	// pollGen cancels stale post-control polling when a newer
	// control action supersedes it.
	pollGen int
}

func localClient() *z.Client {
	var reader phone.Reader
	return z.NewWithProvider(func(op string, b []byte) ([]byte, error) {
		if reader == nil {
			var err error
			reader, err = phone.NewReader()
			if err != nil {
				return nil, err
			}
		}
		data, err := reader.Call(op, string(b))
		return []byte(data), err
	})
}

func newApp() *app {
	return &app{client: localClient(), carMask: ui.NewSignal(true), viewID: ui.NewSignal(0), phone: ui.NewSignal(""), code: ui.NewSignal(""), message: ui.NewSignal(""), busy: ui.NewSignal(""), cooldown: ui.NewSignal(0), refreshing: ui.NewSignal(false), codeStep: ui.NewSignal(false), homeScroll: ui.NewScrollState(), pageScroll: ui.NewScrollState(), page: "boot", booting: true}
}
func (a *app) redraw() { a.viewID.Set(a.viewID.Peek() + 1) }
func (a *app) navigate(page string) {
	a.message.Set("")
	if page != "home" {
		// Detail/account/list pages always open at the top; home
		// keeps its own offset in homeScroll for the return trip.
		a.pageScroll.ScrollTo(0, 0)
	}
	a.page = page
	a.expanded = ""
	a.redraw()
}

// A single job owns the client until the UI thread accepts the result.
func (a *app) job(title string, work func(context.Context) (func(), error)) {
	if a.busy.Peek() != "" {
		return
	}
	a.busy.Set(title)
	a.message.Set("")
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
		defer cancel()
		finish, err := work(ctx)
		c.Post(func() {
			a.busy.Set("")
			a.refreshing.Set(false)
			if err != nil {
				a.booting = false
				if a.page == "boot" {
					a.page = "login"
				}
				if errors.Is(err, z.ErrSessionExpired) {
					a.logout()
				} else if a.page == "home" {
					a.stale = true
					a.redraw()
				}
				a.message.Set(err.Error())
				return
			}
			if finish != nil {
				finish()
			}
		})
	}()
}
func validPhone(p string) bool {
	if len(p) != 11 || p[0] != '1' {
		return false
	}
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
func (a *app) send() {
	if a.cooldown.Peek() != 0 || !validPhone(strings.TrimSpace(a.phone.Peek())) {
		return
	}
	p := strings.TrimSpace(a.phone.Peek())
	c := ui.Current()
	a.job("正在发送验证码", func(ctx context.Context) (func(), error) {
		err := a.client.SendCode(ctx, p)
		return func() {
			a.code.Set("")
			a.codeStep.Set(true)
			a.message.Set("验证码已发送，请查收短信")
			until := time.Now().Add(time.Minute)
			a.cooldown.Set(60)
			go func() {
				for {
					time.Sleep(time.Second)
					remaining := max(0, int(time.Until(until).Round(time.Second)/time.Second))
					c.Post(func() { a.cooldown.Set(remaining) })
					if remaining == 0 {
						return
					}
				}
			}()
		}, err
	})
}
func (a *app) save() string {
	data, err := a.client.Export()
	if err != nil || storeSession(data) != nil {
		return "设备未能保存登录，下次打开需重新验证"
	}
	return ""
}
func (a *app) login() {
	p, k := strings.TrimSpace(a.phone.Peek()), strings.TrimSpace(a.code.Peek())
	a.job("正在验证", func(ctx context.Context) (func(), error) {
		if err := a.client.Login(ctx, p, k); err != nil {
			return nil, err
		}
		warning := a.save()
		return func() { a.warning = warning; a.code.Set(""); a.phone.Set(""); a.navigate("list"); a.load() }, nil
	})
}
func (a *app) resume() {
	a.job("正在检查登录状态", func(ctx context.Context) (func(), error) {
		data, err := loadSession()
		if errors.Is(err, errNoSession) {
			return func() { a.booting = false; a.navigate("login") }, nil
		}
		if err != nil {
			return nil, errors.New("无法读取已保存的登录，请重新验证")
		}
		if a.client.Restore(data) != nil {
			return nil, z.ErrSessionExpired
		}
		return func() { a.load() }, nil
	})
}
func (a *app) load() {
	if a.booting {
		a.page = "list"
	}
	a.job("正在获取车辆", func(ctx context.Context) (func(), error) {
		list, err := a.client.Vehicles(ctx)
		if err != nil {
			return nil, err
		}
		warning := a.save()
		return func() {
			a.warning = warning
			a.vehicles = list
			if len(list) == 1 {
				a.selectCar(0)
			} else {
				a.booting = false
				a.navigate("list")
				if len(list) == 0 {
					a.message.Set("账号下没有可查看的车辆")
				}
			}
		}, nil
	})
}
func (a *app) selectCar(i int) {
	a.index = i
	a.status = z.Status{}
	a.mapCache = staticMapCache{}
	a.mapBmp = nil
	a.checked = time.Time{}
	a.result = ""
	a.stale = false
	a.navigate("home")
	a.refresh()
}
func (a *app) refresh() {
	if a.busy.Peek() != "" {
		a.refreshing.Set(false)
		return
	}
	v := a.vehicles[a.index]
	a.job("正在刷新车况", func(ctx context.Context) (func(), error) {
		status, err := a.client.Status(ctx, v)
		if err != nil {
			return nil, err
		}
		warning := a.save()
		return func() {
			a.warning = warning
			a.accept(status, time.Now())
			a.publishCarState()
			a.booting = false
			a.locate()
			a.fetchSentryPics()
			a.publishBackscreen()
			a.redraw()
		}, nil
	})
}

// accept keeps older cloud replicas from rolling the dashboard backwards.
func (a *app) accept(in z.Status, now time.Time) {
	old := a.status.Updated
	a.checked = now
	a.stale = false
	switch {
	case !old.IsZero() && !in.Updated.IsZero() && in.Updated.Before(old):
		a.result = "云端返回更早的车况，已保留较新记录"
		return
	case in.Updated.IsZero():
		a.result = "本次返回没有整车上报时间"
	case !old.IsZero() && in.Updated.Equal(old):
		a.result = "查询成功，车辆上报时间未变"
	case in.Updated.After(now.Add(2 * time.Minute)):
		a.result = "上报时间超前，请检查手机时钟"
	case now.Sub(in.Updated) >= 15*time.Minute:
		a.result = "上报已超过 15 分钟，车况可能有变化"
	default:
		a.result = ""
	}
	// Charging details can change independently of the primary timestamp.
	a.status = in
	a.result = ""
}
func (a *app) locate() {
	if !hasFix(a.status.Latitude, a.status.Longitude) {
		a.placeName = ""
		a.placeAddress = ""
		return
	}
	if a.looking {
		return
	}
	lat, lon := mapPoint(*a.status.Latitude, *a.status.Longitude, a.status.CoordSystem)
	a.fetchMapPreview(lat, lon)
	a.looking = true
	a.looked = false
	a.placeName = ""
	a.placeAddress = ""
	c := ui.Current()
	go func() {
		// POI-level lookup first (Amap regeo / OSM); the native
		// Geocoder+Nominatim path remains as fallback.
		if d, err := lookupPlace(lat, lon); err == nil && (d.Name != "" || d.Address != "") {
			c.Post(func() {
				a.looking = false
				a.looked = true
				a.placeName = d.Name
				a.placeAddress = d.Address
				if a.placeName == "" {
					a.placeName = d.Address
					a.placeAddress = ""
				}
				a.redraw()
			})
			return
		}
		lookup, err := phone.NewPlaceLookup()
		if err != nil {
			c.Post(func() { a.looking = false; a.looked = true; a.redraw() })
			return
		}
		lookup.Lookup(lat, lon, func(place string) {
			c.Post(func() {
				a.looking = false
				a.looked = true
				a.placeName = place
				a.redraw()
			})
		})
	}()
}

// fetchMapPreview pulls the Amap static-map image for the place card,
// only when the car has moved since the cached preview.
func (a *app) fetchMapPreview(lat, lon float64) {
	if !a.mapCache.needFetch(lat, lon) {
		return
	}
	a.mapCache.begin(lat, lon)
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		png, err := fetchStaticMap(ctx, lat, lon)
		c.Post(func() {
			shown := a.mapCache.finish(lat, lon, png, err)
			if shown == nil {
				a.mapBmp = nil
			} else if bmp, derr := ui.DecodeBitmap(shown); derr == nil {
				a.mapBmp = bmp
			} else {
				a.mapBmp = nil
			}
			a.redraw()
		})
	}()
}

// fetchSentryPics downloads every parking view (top/front/rear/
// left/right) once per URL for the vehicle-location page.
func (a *app) fetchSentryPics() {
	if a.sentryBmps == nil {
		a.sentryBmps = map[string]*ui.Bitmap{}
		a.sentryFetching = map[string]bool{}
	}
	for _, url := range a.status.SentryPics {
		if url == "" || a.sentryBmps[url] != nil || a.sentryFetching[url] {
			continue
		}
		a.sentryFetching[url] = true
		c := ui.Current()
		go func(url string) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
			if err != nil || resp.StatusCode != http.StatusOK {
				return
			}
			c.Post(func() {
				delete(a.sentryFetching, url)
				if bmp, derr := ui.DecodeBitmap(body); derr == nil {
					a.sentryBmps[url] = bmp
					a.redraw()
				}
			})
		}(url)
	}
}

// flashTest sends the flash-lights command exactly once and
// surfaces the gateway code/msg (no tokens, no VIN).
func (a *app) flashTest() { a.sendControl("flash", "闪灯") }

// sendControl fires one formal control action after the in-UI
// second confirmation, then refreshes status so lock/AC state
// reflects the car. Single send; errors surface verbatim.
func (a *app) sendControl(action, label string) {
	if len(a.vehicles) == 0 {
		return
	}
	v := a.vehicles[a.index]
	temp := 22.0
	if a.status.TargetTemp != nil && *a.status.TargetTemp >= 16 && *a.status.TargetTemp <= 32 {
		temp = *a.status.TargetTemp
	}
	a.job("正在发送"+label+"指令", func(ctx context.Context) (func(), error) {
		res, err := a.client.Control(ctx, v, action, temp)
		if err != nil {
			return nil, err
		}
		warning := a.save()
		return func() {
			a.warning = warning
			if res.Kind == "accepted" {
				// No status line: the icon/state flipping is the
				// feedback. Poll until the car reports the change.
				a.ctrlResult = ""
				a.flashResult = ""
				// Optimistic: flip the icon now like the official
				// app; one silent calibration later, no polling
				// full-page refreshes.
				applyOptimistic(action, &a.status)
				a.redraw()
				a.calibrateOnce(action)
			} else {
				a.ctrlResult = fmt.Sprintf("%s失败 kind=%s http=%d code=%s msg=%s",
					label, res.Kind, res.HTTP, res.Code, res.Msg)
				a.flashResult = a.ctrlResult
				a.redraw()
			}
		}, nil
	})
}

// controlReached reports whether status already shows the state
// the action asked for. Flash has no persistent state.
func controlReached(action string, d z.Status) bool {
	want := map[string]struct {
		field *bool
		on    bool
	}{
		"lock":       {d.Locked, true},
		"unlock":     {d.Locked, false},
		"ac_on":      {d.AC, true},
		"ac_off":     {d.AC, false},
		"sentry_on":  {d.Sentry, true},
		"sentry_off": {d.Sentry, false},
	}
	w, ok := want[action]
	return ok && w.field != nil && *w.field == w.on
}

// applyOptimistic flips the controlled field locally on accepted.
func applyOptimistic(action string, d *z.Status) {
	set := func(p **bool, on bool) { v := on; *p = &v }
	switch action {
	case "lock":
		set(&d.Locked, true)
	case "unlock":
		set(&d.Locked, false)
	case "ac_on":
		set(&d.AC, true)
	case "ac_off":
		set(&d.AC, false)
	case "sentry_on":
		set(&d.Sentry, true)
	case "sentry_off":
		set(&d.Sentry, false)
	}
}

// calibrateOnce silently fetches status once after a delay and
// merges only lock/AC/sentry fields; redraws only if they differ
// from the optimistic state. No full refresh, no locate/publish.
func (a *app) calibrateOnce(action string) {
	a.pollGen++
	gen := a.pollGen
	if len(a.vehicles) == 0 {
		return
	}
	v := a.vehicles[a.index]
	c := ui.Current()
	go func() {
		time.Sleep(8 * time.Second)
		status, err := a.client.Status(context.Background(), v)
		if err != nil {
			return
		}
		c.Post(func() {
			if gen != a.pollGen {
				return
			}
			changed := false
			merge := func(dst **bool, src *bool) {
				if src != nil && (*dst == nil || **dst != *src) {
					*dst = src
					changed = true
				}
			}
			merge(&a.status.Locked, status.Locked)
			merge(&a.status.AC, status.AC)
			merge(&a.status.Sentry, status.Sentry)
			if changed {
				if !controlReached(action, a.status) {
					labels := map[string]string{"lock": "锁车", "unlock": "解锁", "ac_on": "开启空调", "ac_off": "关闭空调", "sentry_on": "开启哨兵", "sentry_off": "关闭哨兵"}
					if label, ok := labels[action]; ok {
						a.ctrlResult = label + "指令已接受，但车况未变化，请下拉刷新核对"
					}
				}
				a.redraw()
			}
		})
	}()
}

func (a *app) logout() {
	a.client = localClient()
	a.vehicles = nil
	a.status = z.Status{}
	a.mapCache = staticMapCache{}
	a.mapBmp = nil
	a.checked = time.Time{}
	a.result = ""
	a.warning = ""
	a.stale = false
	a.booting = false
	a.index = 0
	a.phone.Set("")
	a.code.Set("")
	a.codeStep.Set(false)
	a.navigate("login")
	if err := dropSession(); err != nil {
		a.message.Set("设备未能移除登录，请在系统设置中清除应用数据")
	}
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.SystemBars.SetStyle(mygo.BarStyleDark)
		a := newApp()
		mygo.NewWindow(mygo.WindowOptions{Title: "Zeekr", Width: 410, Height: 840, Content: ui.View(a.view)})
	})
	if err := mygo.App.Run(); err != nil {
		panic("无法打开应用")
	}
}
