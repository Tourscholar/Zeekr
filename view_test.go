package main

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	z "zeekrlite/internal/zeekr"
)

func TestChargeSummary(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		charging, plugged *bool
		want              string
	}{
		{&no, &no, "未插枪"}, {&no, &yes, "已插枪 · 未充电"},
		{&yes, &yes, "充电中"}, {nil, nil, "未知"}, {&yes, &no, "状态待确认"},
		{nil, &yes, "已插枪"}, {&no, nil, "未充电"},
	} {
		if got := chargeText(tc.charging, tc.plugged); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestVehicleDetails(t *testing.T) {
	pressure, temp := 267., 13.
	if got := wheel(&pressure, &temp); got != "267 kPa    /    13°C" {
		t.Fatal(got)
	}
	zero := 0.
	if num(&zero, "°C") != "0°C" || num(nil, "°C") != "—" {
		t.Fatal("missing value became zero")
	}
}

func TestDashboardCards(t *testing.T) {
	const vin = "TESTVIN0000000001"
	const address = "测试市测试区很长的道路名称八十八号测试园区东区停车场南入口"
	lat, lon, km := 31.0, 121.0, 2147.0
	for _, width := range []float32{360, 412} {
		t.Run(fmt.Sprintf("%gdp", width), func(t *testing.T) {
			a := newApp()
			a.vehicles = []z.Vehicle{{ID: vin}}
			a.status = z.Status{Latitude: &lat, Longitude: &lon, ServiceKM: &km}
			a.placeName = address
			a.car = fakeCarStage{}
			view := ui.NewTester(func() {
				ui.Current().SetTheme(ui.LightTheme())
				a.homePage()
			}, width, 900)
			defer view.Close()

			bounds := func(label string) ui.Rect {
				t.Helper()
				box, found := view.Find(label)
				if !found || box.W <= 0 || box.X < 0 || box.X+box.W > width {
					t.Fatalf("%q is missing or outside the viewport: %+v", label, box)
				}
				return box
			}
			bounds("ZEEKR")
			energy, trip := bounds("能量管理"), bounds("行程统计")
			cabin, charge := bounds("座舱"), bounds("充电")
			sentry, position := bounds("哨兵模式"), bounds(address)
			tyre, service := bounds("胎压监测"), bounds("保养")
			// Two independent columns: left energy/cabin/sentry/tyre,
			// right trip/charge/place/service, heights by content.
			if !(energy.X < trip.X && cabin.X == energy.X && sentry.X == energy.X && tyre.X == energy.X &&
				charge.X == trip.X && service.X == trip.X && position.X > energy.X) {
				t.Fatalf("cards are not two columns: %+v %+v %+v %+v %+v %+v %+v %+v",
					energy, trip, cabin, charge, sentry, position, tyre, service)
			}
			if !(energy.Y < cabin.Y && cabin.Y < sentry.Y && sentry.Y < tyre.Y) {
				t.Fatalf("unexpected card reading order")
			}
			// Cards size to content in two independent columns; the
			// place card has no find-car row, its map preview takes
			// the space.
			location := bounds("车辆位置，" + address + "，查看地图")
			if !(energy.X < trip.X && cabin.X == energy.X && charge.X == trip.X) {
				t.Fatalf("cards not in two columns: %+v %+v %+v %+v", energy, trip, cabin, charge)
			}
			if _, found := view.Find("寻车"); found {
				t.Fatal("find-car row should be gone from the dashboard")
			}
			if _, found := view.Find("3D"); found {
				t.Fatal("3D hint pill should be gone; the hero car is live")
			}
			// Hero car is the live interactive stage, not a static image.
			bounds("极氪 001，拖动旋转车模，双指缩放，双击复位")
			addressBox := bounds(address)
			if addressBox.X+addressBox.W > location.X+location.W || addressBox.Y+addressBox.H > location.Y+location.H {
				t.Fatalf("address did not wrap within the card: %+v in %+v", addressBox, location)
			}
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			click("能量管理，查看详情")
			if a.page != "detail:energy" {
				t.Fatalf("energy card opened %q", a.page)
			}
			view.Scroll(ui.Point{X: width / 2, Y: 640}, 0, 450)
			bounds("距下次保养 · 剩余 2147 km")
			click("车辆位置，" + address + "，查看地图")
			if a.page != "map" {
				t.Fatalf("location opened %q", a.page)
			}
		})
	}
}

func TestDashboardMissingLocationIsReadOnly(t *testing.T) {
	view := ui.NewTester(func() { new(app).locationRows(z.Status{}) }, 360, 200)
	defer view.Close()
	if _, shown := view.Find("暂无位置"); !shown {
		t.Fatal("missing location state is absent")
	}
	if _, shown := view.AccessByRole(ui.RoleButton, ""); shown {
		t.Fatal("missing location should have no map action")
	}
}

func TestDetailPages(t *testing.T) {
	for key, want := range map[string]string{
		"energy": "平均电耗", "trip": "本月里程", "cabin": "车内温度",
		"charge": "充电上限", "sentry": "驻车制动", "tyre": "左前", "service": "距下次保养",
	} {
		a := newApp()
		view := ui.NewTester(func() {
			ui.Current().SetTheme(ui.LightTheme())
			ui.ScrollView().Style(full).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16)).Children(func() { a.detailPage(key) })
			})
		}, 390, 780)
		if _, found := view.Find(detailTitles[key]); !found {
			t.Errorf("%s: title missing", key)
		}
		if _, found := view.Find(want); !found {
			t.Errorf("%s: %q missing", key, want)
		}
		if err := view.Click("返回"); err != nil {
			t.Errorf("%s: back: %v", key, err)
		} else if a.page != "home" {
			t.Errorf("%s: back opened %q", key, a.page)
		}
		view.Close()
	}
	// Cabin detail keeps the seat/comfort expander.
	a := newApp()
	view := ui.NewTester(func() {
		ui.Current().SetTheme(ui.LightTheme())
		ui.ScrollView().Style(full).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(16)).Children(func() { a.detailPage("cabin") })
		})
	}, 390, 780)
	defer view.Close()
	const seats = "座椅与舒适，全部关闭"
	view.Scroll(ui.Point{X: 195, Y: 640}, 0, 900)
	if err := view.Click(seats); err != nil {
		t.Fatal(err)
	}
	if _, found := view.Find("主驾座椅加热"); !found {
		t.Fatal("seat details missing after expanding")
	}
}

type fakePlaceMap struct{ shows int }

func (f *fakePlaceMap) NativeView() uintptr                 { return 0 }
func (f *fakePlaceMap) Show(float64, float64, func(string)) { f.shows++ }
func (f *fakePlaceMap) Close()                              {}

func TestMapPageChrome(t *testing.T) {
	a := newApp()
	lat, lon := 31.0, 121.0
	a.status = z.Status{Latitude: &lat, Longitude: &lon}
	a.placeName = "测试路 测试区 测试市"
	fake := &fakePlaceMap{}
	a.place = fake
	view := ui.NewTester(func() {
		ui.Current().SetTheme(ui.LightTheme())
		ui.Column().Style(full).Children(a.mapPage)
	}, 390, 780)
	defer view.Close()
	for _, want := range []string{"返回", "导航", "寻车", "测试路 测试区 测试市"} {
		box, found := view.Find(want)
		if !found || box.X < 0 || box.X+box.W > 390 || box.Y < 0 || box.Y+box.H > 780 {
			t.Errorf("map chrome %q missing or outside viewport: %+v", want, box)
		}
	}
	before := fake.shows
	if err := view.Click("寻车"); err != nil {
		t.Fatal(err)
	}
	if fake.shows <= before {
		t.Fatal("寻车 did not recenter the map on the car")
	}
}

type fakeCarStage struct{}

func (fakeCarStage) NativeView() uintptr { return 0 }
func (fakeCarStage) Reset()              {}
func (fakeCarStage) ImportModel() error  { return nil }

func TestModelPageChrome(t *testing.T) {
	a := newApp()
	a.car = fakeCarStage{}
	a.page = "model"
	view := ui.NewTester(func() {
		ui.Current().SetTheme(ui.LightTheme())
		ui.Column().Style(full).Children(a.modelPage)
	}, 390, 780)
	defer view.Close()
	for _, want := range []string{"返回", "拖动旋转 · 双指缩放 · 双击复位"} {
		box, found := view.Find(want)
		if !found || box.X < 0 || box.X+box.W > 390 || box.Y < 0 || box.Y+box.H > 780 {
			t.Errorf("model chrome %q missing or outside viewport: %+v", want, box)
		}
	}
	if err := view.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if a.page != "home" {
		t.Fatalf("model back opened %q", a.page)
	}
}

// Returning from a detail page must restore the home scroll offset,
// while detail pages themselves always open at the top.
func TestNavigateScrollStates(t *testing.T) {
	a := newApp()
	a.homeScroll.ScrollTo(0, 500)
	a.pageScroll.ScrollTo(0, 300)
	a.navigate("detail:energy")
	if _, y, ok := a.pageScroll.Target(); !ok || y != 0 {
		t.Fatalf("detail page not reset to top: y=%v ok=%v", y, ok)
	}
	a.navigate("home")
	if _, y, ok := a.homeScroll.Target(); !ok || y != 500 {
		t.Fatalf("home offset not preserved: y=%v ok=%v", y, ok)
	}
}

func TestValidPhoneAndMask(t *testing.T) {
	if !validPhone("13800000000") || validPhone("23800000000") || validPhone("1380000000") || validPhone("1380000000a") {
		t.Fatal("validPhone mismatch")
	}
	if maskPhone("13800000000") != "138****0000" {
		t.Fatal("maskPhone mismatch")
	}
}
