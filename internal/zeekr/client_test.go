package zeekr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const phone = "13000000000"
const code = "000000"

func TestReadOnly(t *testing.T) {
	ctx := context.Background()
	steps := []struct{ op, body, reply string }{
		{"sendCode", `{"phone":"13000000000"}`, `{"session":{"device":"x"}}`},
		{"login", `{"phone":"13000000000","code":"000000","session":{"device":"x"}}`, `{"session":{"mock":1}}`},
		{"vehicles", `{"session":{"mock":1}}`, `{"vehicles":[{"ID":"a","Name":"7X"}],"session":{"mock":2}}`},
		{"status", `{"session":{"mock":2},"id":"a"}`, `{"status":{"Battery":0,"Range":321,"PressureFL":245,"Locked":false,"Charging":null,"Updated":"2026-01-01T00:00:00Z"}}`},
		{"vehicles", `{"session":{"mock":2}}`, `{"error":"expired"}`},
	}
	SetDefaultProvider(func(op string, data []byte) ([]byte, error) {
		if len(steps) == 0 || op != steps[0].op || string(data) != steps[0].body {
			t.Fatal("request contract mismatch")
		}
		reply := steps[0].reply
		steps = steps[1:]
		return []byte(reply), nil
	})
	t.Cleanup(func() { SetDefaultProvider(nil) })
	c := New()
	if c.SendCode(ctx, phone) != nil {
		t.Fatal("send failed")
	}
	if _, err := c.Export(); err == nil {
		t.Fatal("challenge exported")
	}
	if c.Login(ctx, phone, code) != nil {
		t.Fatal("login failed")
	}
	list, err := c.Vehicles(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "7X" {
		t.Fatal("vehicle list failed")
	}
	if _, err = c.Status(ctx, Vehicle{ID: "b"}); err == nil {
		t.Fatal("unbound vehicle")
	}
	s, err := c.Status(ctx, list[0])
	if err != nil || s.Battery == nil || *s.Battery != 0 || s.Locked == nil || *s.Locked || s.Charging != nil || s.Outside != nil || s.Updated.IsZero() || s.PressureFL == nil || *s.PressureFL != 245 || s.Range == nil || *s.Range != 321 {
		t.Fatal("status mismatch")
	}
	data, err := c.Export()
	if err != nil || string(data) != `{"session":{"mock":2}}` || c.Restore(data) != nil {
		t.Fatal("session round trip failed")
	}
	if _, err = c.Status(ctx, list[0]); err == nil {
		t.Fatal("stale binding")
	}
	if _, err = c.Vehicles(ctx); err != ErrSessionExpired || len(steps) != 0 {
		t.Fatal("expiry failed")
	}
	if _, err = c.Export(); err == nil {
		t.Fatal("expired session exported")
	}
}

func TestNoDisclosure(t *testing.T) {
	ctx := context.Background()
	for _, reply := range []string{"", `{"error":"private"}`, `{"session":null}`, `private`} {
		c := NewWithProvider(func(string, []byte) ([]byte, error) {
			if reply == "" {
				return nil, errors.New("private")
			}
			return []byte(reply), nil
		})
		if err := c.Login(ctx, phone, code); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe provider response")
		}
	}
}

func TestFlashRidesStatusOpAndSurfacesProviderError(t *testing.T) {
	ctx := context.Background()
	var ops []string
	c := NewWithProvider(func(op string, data []byte) ([]byte, error) {
		ops = append(ops, op+":"+string(data))
		switch len(ops) {
		case 1:
			return []byte(`{"vehicles":[{"ID":"a","Name":"001"}],"session":{"mock":1}}`), nil
		default:
			return nil, errors.New("host rejected op abcdefghijklmnopqrstuvwxyz0123456789")
		}
	})
	if err := c.Restore([]byte(`{"session":{"mock":0}}`)); err != nil {
		t.Fatal(err)
	}
	list, err := c.Vehicles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Flash(ctx, list[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 2 || !strings.HasPrefix(ops[1], `status:{"session":{"mock":1},"id":"a","control":"flash"}`) {
		t.Fatalf("flash must ride status op with marker: %v", ops)
	}
	if res.Kind != "provider" || res.Code != "provider" ||
		!strings.Contains(res.Msg, "host rejected op") ||
		strings.Contains(res.Msg, "abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("provider error not surfaced/sanitized: %+v", res)
	}
}

func TestInvalidInput(t *testing.T) {
	c := NewWithProvider(func(string, []byte) ([]byte, error) { t.Fatal("unexpected request"); return nil, nil })
	ctx := context.Background()
	if c.SendCode(ctx, "bad") == nil || c.Login(ctx, phone, "bad") == nil || c.Restore([]byte(`{"session":null}`)) == nil {
		t.Fatal("invalid input accepted")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if c.SendCode(ctx, phone) == nil {
		t.Fatal("canceled context accepted")
	}
}
