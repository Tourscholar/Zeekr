// Package zeekr serializes read-only requests to an in-process provider.
package zeekr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sync"
	"time"
)

type Vehicle struct{ ID, Name, Model string }

// Status uses percent, km, Celsius, kW, minutes, km/h and kPa.
// Missing measurements stay nil. Updated uses RFC3339 or the zero time.
type Status struct {
	TempFL, TempFR, TempRL, TempRR                                     *float64
	AuxVoltage, Consumption, Limit, PM25, ServiceDays, ServiceKM       *float64
	AC                                                                 *bool
	Battery, Range, Odometer, Cabin, Outside, Power, Minutes, Speed    *float64
	PressureFL, PressureFR, PressureRL, PressureRR                     *float64
	Locked, Charging, Plugged, DoorsClosed, WindowsClosed, TrunkClosed *bool
	DoorFL, DoorFR, DoorRL, DoorRR                                     *bool // true = open
	Humidity, TargetTemp, Trip1, Trip2                                 *float64
	ChargeVoltage, ChargeCurrent, ChargeSpeed                          *float64
	AuxSOC, AuxHealth                                                  *float64
	WindowPosFL, WindowPosFR, WindowPosRL, WindowPosRR                 *float64
	SeatHeatFL, SeatHeatFR, SeatHeatRL, SeatHeatRR                     *float64
	SeatVentFL, SeatVentFR                                             *float64
	Defrost, SteeringHeat, CurtainOpen, SunroofOpen                    *bool
	HoodClosed, ChargeLidClosed, ParkBrake, Sentry, EngineOn           *bool
	ServiceWarning, TyreWarning                                        *bool
	MonthMileage, MonthAvgEC, LastChargeKWh, LastChargeMinutes         *float64
	LastChargeTime                                                     string
	SentryPics                                                         []string
	SentryPicLabels                                                    []string
	SentryPicTime                                                      string
	Diag                                                               string
	Updated                                                            time.Time
	Latitude, Longitude, Altitude                                      *float64
	PositionValid                                                      *bool
	CoordSystem                                                        string
}

// Provider handles these JSON operations synchronously, with its own timeout.
// sendCode {phone} -> nil or {session?} (temporary challenge only)
// login {phone,code,session?} -> {session}
// vehicles {session} -> {vehicles:[]Vehicle,session?}
// status {session,id} -> {status:Status,session?}
// Session is opaque non-null JSON, refreshed when supplied. Never persist
// SMS codes. Validate ownership in the provider on every read. Use verified
// TLS for network traffic. Never log requests, responses or provider errors.
type Provider func(op string, request []byte) ([]byte, error)

var (
	// ErrSessionExpired tells the client to discard the current session.
	ErrSessionExpired = errors.New("登录已失效，请重新登录")
	ErrInvalidCode    = errors.New("验证码错误或已过期")
	ErrRateLimited    = errors.New("请求过于频繁，请稍后重试")
	errResponse       = errors.New("车辆数据格式无效")
	phonePattern      = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	codePattern       = regexp.MustCompile(`^[0-9]{4,8}$`)
	defaults          struct {
		sync.Mutex
		provider Provider
	}
)

// SetDefaultProvider sets the callback for subsequently created clients.
func SetDefaultProvider(p Provider) {
	defaults.Lock()
	defer defaults.Unlock()
	defaults.provider = p
}
func New() *Client {
	defaults.Lock()
	defer defaults.Unlock()
	return NewWithProvider(defaults.provider)
}
func NewWithProvider(p Provider) *Client { return &Client{provider: p} }

type Client struct {
	mu                 sync.Mutex
	provider           Provider
	session, challenge json.RawMessage
	phone              string
	bound              map[string]bool
}

type request struct {
	Phone   string          `json:"phone,omitempty"`
	Code    string          `json:"code,omitempty"`
	Session json.RawMessage `json:"session,omitempty"`
	ID      string          `json:"id,omitempty"`
	// Flash marks the one-shot flash-lights probe. It rides the
	// "status" op because the shipped Kotlin host whitelists only
	// sendCode/login/vehicles/status and rejects unknown ops before
	// they reach Python (the 0.10.17 generic failure).
	Flash bool `json:"flash,omitempty"`
	// Control names a formal remote-control action (flash/lock/
	// unlock/ac_on/ac_off), riding the same whitelisted status op.
	Control string  `json:"control,omitempty"`
	Temp    float64 `json:"temp,omitempty"`
}
type response struct {
	Error    string          `json:"error,omitempty"`
	Session  json.RawMessage `json:"session,omitempty"`
	Vehicles []Vehicle       `json:"vehicles,omitempty"`
	Status   *Status         `json:"status,omitempty"`
	Flash    *FlashResult    `json:"flash,omitempty"`
	Control  *FlashResult    `json:"control,omitempty"`
}

// FlashResult is the gateway reply to the harmless flash-lights
// control probe: HTTP status, business code/msg and a coarse kind
// (accepted / business / http / exception / provider), sanitized so
// it never carries tokens or VINs.
type FlashResult struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	HTTP int    `json:"http,omitempty"`
	Kind string `json:"kind,omitempty"`
}

var longTokenPattern = regexp.MustCompile(`[A-Za-z0-9_\-]{24,}`)

// sanitizeDiag masks long token-like runs and caps length, so a raw
// provider/gateway error can be shown for screenshot reporting.
func sanitizeDiag(s string) string {
	s = longTokenPattern.ReplaceAllString(s, "…")
	if r := []rune(s); len(r) > 140 {
		s = string(r[:140]) + "…"
	}
	return s
}

func validSession(raw json.RawMessage) bool {
	return len(raw) > 0 && len(raw) <= 1<<20 && !bytes.Equal(raw, []byte("null")) && !bytes.Equal(raw, []byte(`""`))
}

func (c *Client) reset(s json.RawMessage) {
	c.session, c.bound, c.phone, c.challenge = s, nil, "", nil
}

// call runs with c.mu held. Only predefined safe errors cross the boundary.
func (c *Client) call(ctx context.Context, op string, in request) (response, error) {
	var out response
	if ctx.Err() != nil {
		return out, errors.New("请求已取消或超时")
	}
	if c.provider == nil {
		return out, errors.New("尚未接入极氪只读客户端")
	}
	data, err := json.Marshal(in)
	if err != nil {
		return out, errResponse
	}
	raw, err := c.provider(op, data)
	if err != nil {
		switch {
		case errors.Is(err, ErrSessionExpired):
			c.reset(nil)
			return out, ErrSessionExpired
		case errors.Is(err, ErrInvalidCode):
			return out, ErrInvalidCode
		case errors.Is(err, ErrRateLimited):
			return out, ErrRateLimited
		default:
			if in.Flash || in.Control != "" {
				// The probe exists to surface the real failure:
				// host/provider errors must not collapse into the
				// generic network message.
				return response{Flash: &FlashResult{
					Code: "provider", Kind: "provider",
					Msg: sanitizeDiag(err.Error()),
				}}, nil
			}
			return out, errors.New("请求失败，请检查网络或稍后重试")
		}
	}
	if ctx.Err() != nil {
		return out, errors.New("请求已取消或超时")
	}
	if op == "sendCode" && len(raw) == 0 {
		return out, nil
	}
	if len(raw) > 2<<20 || json.Unmarshal(raw, &out) != nil || (out.Session != nil && !validSession(out.Session)) {
		return response{}, errResponse
	}
	switch out.Error {
	case "":
		return out, nil
	case "expired":
		c.reset(nil)
		return response{}, ErrSessionExpired
	case "login":
		return response{}, errors.New("登录失败，请检查验证码或重新登录")
	case "sms":
		return response{}, errors.New("验证码发送失败，请稍后重试")
	default:
		if in.Flash || in.Control != "" {
			return response{Flash: &FlashResult{
				Code: "error:" + sanitizeDiag(out.Error), Kind: "provider",
				Msg: "provider returned error",
			}}, nil
		}
		return response{}, errors.New("车辆服务暂不可用，请稍后重试")
	}
}

func (c *Client) SendCode(ctx context.Context, phone string) error {
	if !phonePattern.MatchString(phone) {
		return errors.New("请输入正确的大陆手机号")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out, err := c.call(ctx, "sendCode", request{Phone: phone})
	if err == nil {
		c.phone, c.challenge = phone, out.Session
	}
	return err
}
func (c *Client) Login(ctx context.Context, phone, code string) error {
	if !phonePattern.MatchString(phone) || !codePattern.MatchString(code) {
		return errors.New("请检查手机号和验证码")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	in := request{Phone: phone, Code: code}
	if phone == c.phone {
		in.Session = c.challenge
	}
	out, err := c.call(ctx, "login", in)
	if err != nil {
		return err
	}
	if out.Session == nil {
		return errResponse
	}
	c.reset(out.Session)
	return nil
}
func (c *Client) Vehicles(ctx context.Context) ([]Vehicle, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return nil, ErrSessionExpired
	}
	out, err := c.call(ctx, "vehicles", request{Session: c.session})
	if err != nil {
		return nil, err
	}
	if out.Vehicles == nil {
		return nil, errResponse
	}
	bound := make(map[string]bool, len(out.Vehicles))
	for _, v := range out.Vehicles {
		if v.ID == "" || bound[v.ID] {
			return nil, errResponse
		}
		bound[v.ID] = true
	}
	c.bound = bound
	if out.Session != nil {
		c.session = out.Session
	}
	return out.Vehicles, nil
}
func (c *Client) Status(ctx context.Context, v Vehicle) (Status, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return Status{}, ErrSessionExpired
	}
	if !c.bound[v.ID] {
		return Status{}, errors.New("请刷新已绑定车辆列表后重试")
	}
	out, err := c.call(ctx, "status", request{Session: c.session, ID: v.ID})
	if err != nil {
		return Status{}, err
	}
	if out.Status == nil {
		return Status{}, errResponse
	}
	if out.Session != nil {
		c.session = out.Session
	}
	return *out.Status, nil
}

// Flash sends the flash-lights command (find-car) for a bound vehicle.
func (c *Client) Flash(ctx context.Context, v Vehicle) (FlashResult, error) {
	return c.Control(ctx, v, "flash", 0)
}

// Control sends one formal remote-control action (flash/lock/unlock/
// ac_on/ac_off) exactly once over the SMS session and reports the
// gateway code/msg. It rides the whitelisted "status" op with the
// control marker; see request.Control. The Python bridge maps the
// action to its serviceId parameters (upstream zeekr_ha).
func (c *Client) Control(ctx context.Context, v Vehicle, action string, temp float64) (FlashResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return FlashResult{}, ErrSessionExpired
	}
	if !c.bound[v.ID] {
		return FlashResult{}, errors.New("请刷新已绑定车辆列表后重试")
	}
	out, err := c.call(ctx, "status", request{Session: c.session, ID: v.ID, Control: action, Temp: temp})
	if err != nil {
		return FlashResult{}, err
	}
	res := out.Control
	if res == nil {
		res = out.Flash
	}
	if res == nil {
		return FlashResult{}, errResponse
	}
	res.Code = sanitizeDiag(res.Code)
	res.Msg = sanitizeDiag(res.Msg)
	res.Kind = sanitizeDiag(res.Kind)
	if out.Session != nil {
		c.session = out.Session
	}
	return *res, nil
}

// Export returns confidential JSON for encrypted storage by the caller.
func (c *Client) Export() ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return nil, ErrSessionExpired
	}
	return json.Marshal(request{Session: c.session})
}

// Restore requires a fresh Vehicles call before Status.
func (c *Client) Restore(data []byte) error {
	var in struct {
		Session json.RawMessage `json:"session"`
	}
	if len(data) > 2<<20 || json.Unmarshal(data, &in) != nil || !validSession(in.Session) {
		return ErrSessionExpired
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reset(in.Session)
	return nil
}
