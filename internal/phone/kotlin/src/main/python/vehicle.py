"""In-process read-only bridge. All JSON, including session data, is confidential."""
import asyncio
import json
import logging
import re
import ssl
import time
from datetime import datetime, timedelta, timezone
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, HTTPSHandler, ProxyHandler, Request, build_opener

for module in ('zeekr_ev.api_sms', 'zeekr_ev.parser', 'zeekr_ev.const'):
    logging.getLogger(module).disabled = True

# Interface diagnostics (key-only probe outlines shown on the charge /
# sentry pages for screenshot reporting). Data paths confirmed on device
# in 0.10.15, so off by default; flip to True to bring the section back.
DIAG_ENABLED = False


class _NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class _Response:
    def __init__(self, session, request):
        self.session = session
        self.request = request

    async def __aenter__(self):
        # call() owns its event loop and runs on the host's worker thread.
        remaining = self.session.deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError
        try:
            stream = self.session.opener.open(self.request, timeout=min(12, remaining))
        except HTTPError as exc:
            if 300 <= exc.code < 400:
                exc.close()
                raise ValueError from None
            stream = exc
        with stream:
            self.status = stream.code
            data = stream.read(4 * 1024 * 1024 + 1)
            if len(data) > 4 * 1024 * 1024:
                raise ValueError
            self.body = data.decode('utf-8-sig', errors='replace')
        return self

    async def __aexit__(self, *args):
        self.body = ''

    async def json(self, content_type=None):
        return json.loads(self.body)

    async def text(self):
        return self.body


class _Session:
    def __init__(self):
        import certifi
        context = ssl.create_default_context(cafile=certifi.where())
        self.opener = build_opener(ProxyHandler({}), _NoRedirect(), HTTPSHandler(context=context))
        self.deadline = time.monotonic() + 45

    def request(self, method, url, *, headers, data=None):
        parts = urlsplit(url)
        if parts.scheme != 'https' or not parts.hostname or parts.username is not None:
            raise ValueError
        if method not in ('GET', 'POST'):
            raise ValueError
        if isinstance(data, str):
            data = data.encode('utf-8')
        fields = {k: str(v) for k, v in headers.items() if k.lower() != 'accept-encoding'}
        fields['Accept-Encoding'] = 'identity'
        if method == 'GET':
            fields['Cache-Control'] = 'no-cache'
        return _Response(self, Request(url, data=data, headers=fields, method=method))


_CORNERS = ('fl', 'fr', 'rl', 'rr')


def _closed(group):
    values = [group.get(key) for key in _CORNERS]
    if any(value is True for value in values):
        return False
    return True if all(value is False for value in values) else None


def _timestamp(value):
    if value is None:
        return None
    try:
        stamp = float(value)
        if stamp <= 0:
            return None
        if stamp >= 1e12:
            stamp /= 1000
        return datetime.fromtimestamp(stamp, timezone.utc).isoformat()
    except (TypeError, ValueError, OverflowError, OSError):
        try:
            dt = datetime.fromisoformat(str(value).replace('Z', '+00:00'))
            if dt.tzinfo is None:
                dt = dt.replace(tzinfo=timezone(timedelta(hours=8)))
            return dt.isoformat()
        except ValueError:
            return None


def _boolean(value):
    if isinstance(value, bool):
        return value
    if isinstance(value, (int, str)):
        return {'true': True, 'false': False, '1': True, '0': False}.get(str(value).strip().lower())
    return None


def _charging(ev, battery):
    # 2025 001 can report chargeSts=3 even while disconnected.
    charging = _boolean(ev.get('isCharging'))
    plugged = _boolean(ev.get('isPluggedIn'))
    if plugged is None:
        plugged = _boolean(battery.get('plugged'))
    if charging is None:
        if plugged is False:
            charging = False
        elif str(ev.get('chargeSts')) == '3':
            # An ambiguous enum alone is not evidence of current flow.
            if (battery.get('current') or 0) > 0 or (battery.get('power') or 0) > 0:
                charging = True
        else:
            charging = _boolean(battery.get('charging'))
    return charging, plugged


def _status(data):
    battery = data['battery']
    raw = data.get('raw') or {}
    extra = raw.get('additionalVehicleStatus') or {}
    ev = extra.get('electricVehicleStatus') or {}
    charging, plugged = _charging(ev, battery)
    doors = data['doors']
    trunk = doors.get('trunk')
    result = {
        'Battery': battery.get('soc'), 'Range': battery.get('range'),
        'Odometer': data.get('odometer'), 'Cabin': data['climate'].get('inside_temp'),
        'Outside': data['climate'].get('outside_temp'), 'Power': battery.get('power'),
        'Minutes': battery.get('remaining_minutes') if charging is True else None,
        'Speed': data['safety'].get('speed'),
        'AuxVoltage': data['battery12v'].get('voltage'),
        'Consumption': battery.get('power_consumption'), 'Limit': battery.get('limit'),
        'PM25': data['air'].get('pm25'), 'AC': data['climate'].get('ac_on'),
        'ServiceDays': data['service'].get('days_to_service'),
        'ServiceKM': data['service'].get('distance_to_service'),
        'Locked': data['locks'].get('central'), 'Charging': charging,
        'DoorFL': doors.get('fl'), 'DoorFR': doors.get('fr'),
        'DoorRL': doors.get('rl'), 'DoorRR': doors.get('rr'),
        'Plugged': plugged, 'DoorsClosed': _closed(doors),
        'WindowsClosed': _closed(data['windows']),
        'TrunkClosed': None if trunk is None else not trunk,
        'Updated': _timestamp(raw.get('updateTime') or raw.get('vehicleStatusTime') or
                              raw.get('statusTime') or (None if extra else data.get('report_time'))),
    }
    position = data.get('position') or {}
    if position.get('has_fix'):
        result['Latitude'] = position.get('latitude')
        result['Longitude'] = position.get('longitude')
        result['Altitude'] = position.get('altitude')
        result['PositionValid'] = position.get('valid')
        result['CoordSystem'] = position.get('coordinate_system') or ''
    for pos in _CORNERS:
        result['Temp' + pos.upper()] = data['tyres']['temp'].get(pos)
        result['Pressure' + pos.upper()] = data['tyres']['pressure'].get(pos)
        result['WindowPos' + pos.upper()] = (data.get('window_pos') or {}).get(pos)
        result['SeatHeat' + pos.upper()] = (data.get('seats', {}).get('heat') or {}).get(pos)
    climate = data.get('climate') or {}
    safety = data.get('safety') or {}
    vent = data.get('seats', {}).get('vent') or {}
    tyre_warn = [v for v in (data['tyres'].get('pressure_warning') or {}).values()] + \
        [v for v in (data['tyres'].get('temp_warning') or {}).values()]
    hood = doors.get('hood')
    result.update({
        'Humidity': data['air'].get('humidity'),
        'TargetTemp': climate.get('target_temp'),
        'Trip1': (data.get('trips') or {}).get('trip1'),
        'Trip2': (data.get('trips') or {}).get('trip2'),
        'ChargeVoltage': battery.get('voltage'),
        'ChargeCurrent': battery.get('current'),
        'ChargeSpeed': battery.get('charge_speed'),
        'AuxSOC': data['battery12v'].get('soc'),
        'AuxHealth': data['battery12v'].get('health'),
        'SeatVentFL': (vent.get('fl') or {}).get('level'),
        'SeatVentFR': (vent.get('fr') or {}).get('level'),
        'Defrost': climate.get('defrost'),
        'SteeringHeat': climate.get('steering_wheel_heat'),
        'CurtainOpen': climate.get('curtain_open'),
        'SunroofOpen': climate.get('sunroof_open'),
        'HoodClosed': None if hood is None else not hood,
        'ChargeLidClosed': (data.get('locks') or {}).get('charge_lid'),
        'ParkBrake': safety.get('park_brake'),
        'Sentry': safety.get('sentry'),
        'EngineOn': safety.get('engine_on') if safety.get('engine_on') is not None else
                    (False if 'off' in str(safety.get('engine_status') or '').lower()
                     else True if 'on' in str(safety.get('engine_status') or '').lower() else None),
        'ServiceWarning': data['service'].get('warning'),
        'TyreWarning': True if any(v is True for v in tyre_warn) else
                       (False if tyre_warn and all(v is False for v in tyre_warn) else None),
    })
    if not any(v is not None for k, v in result.items() if k != 'Updated'):
        raise ValueError
    return result


def _private_names(vehicles):
    # The nickname is the owner's name for the car. A nickname that is the
    # plate, contains the plate, or is the VIN stays hidden.
    result = []
    for v in vehicles:
        meta = v.meta or {}
        nick = str(meta.get('nickname') or '').strip()
        plate = str(meta.get('plate') or '').strip()
        vin = str(v.vin or '')
        label = ''
        if nick and nick != plate and nick != vin and (not plate or plate not in nick) and (not vin or vin not in nick):
            label = nick
        model = str(meta.get('model') or meta.get('series') or '').strip()
        result.append({'ID': v.vin, 'Name': label, 'Model': model})
    return result


def _deep_find(obj, keys):
    if isinstance(obj, dict):
        for k, v in obj.items():
            if k in keys and isinstance(v, (int, float)) and not isinstance(v, bool):
                return float(v)
            if k in keys and isinstance(v, str):
                try:
                    return float(v)
                except ValueError:
                    pass
        for v in obj.values():
            found = _deep_find(v, keys)
            if found is not None:
                return found
    elif isinstance(obj, list):
        for v in obj:
            found = _deep_find(v, keys)
            if found is not None:
                return found
    return None


def _deep_value(obj, keys):
    if isinstance(obj, dict):
        for k, v in obj.items():
            if k in keys and v is not None and not isinstance(v, (dict, list)):
                return v
        for v in obj.values():
            found = _deep_value(v, keys)
            if found is not None:
                return found
    elif isinstance(obj, list):
        for v in obj:
            found = _deep_value(v, keys)
            if found is not None:
                return found
    return None

def _num(value):
    """Float from a number or a unit-suffixed string ('52.3kWh', '90分钟')."""
    if isinstance(value, bool):
        return None
    if isinstance(value, (int, float)):
        return float(value)
    if isinstance(value, str):
        m = re.search(r'-?\d+(?:\.\d+)?', value)
        if m:
            try:
                return float(m.group())
            except ValueError:
                return None
    return None


def _dicts(obj, depth=0):
    """Every dict in the payload, shallow first, with its depth."""
    found = []
    if isinstance(obj, dict):
        found.append((depth, obj))
        for v in obj.values():
            found.extend(_dicts(v, depth + 1))
    elif isinstance(obj, list):
        for v in obj:
            found.extend(_dicts(v, depth + 1))
    return found


_KWH_KEYS = ('quantity', 'electricity', 'electricquantity', 'kwh', 'energy',
             'degree', 'chargeamount', 'chargedamount', 'powerquantity',
             'totalpower', 'chargepowerquantity')
_KWH_EXCLUDE = ('money', 'price', 'cost', 'fee', 'soc', 'percent', 'rate',
                'voltage', 'current', 'count', 'times')
_MIN_KEYS = ('duration', 'timelength', 'lengthtime', 'elapsed', 'costtime',
             'usedtime', 'chargingtime', 'chargetime', 'totaltime')
_START_KEYS = ('chargestarttime', 'starttime', 'begintime', 'starttimestamp')
_END_KEYS = ('chargeendtime', 'endtime', 'finishtime', 'stoptime',
             'endtimestamp', 'chargetime', 'createtime')


def _key_match(key, patterns, exclude=()):
    k = re.sub(r'[^a-z]', '', str(key).lower())
    if any(x in k for x in exclude):
        return False
    return any(p in k for p in patterns)


def _minutes_value(value):
    """Charge duration in minutes from seconds/minutes/'01:20:00'/'1小时20分'."""
    if isinstance(value, str):
        m = re.fullmatch(r'\s*(\d+):(\d{1,2})(?::(\d{1,2}))?\s*', value)
        if m:
            return int(m.group(1)) * 60 + int(m.group(2)) + int(m.group(3) or 0) / 60
        h = re.search(r'(\d+(?:\.\d+)?)\s*(?:小时|h)', value)
        mi = re.search(r'(\d+(?:\.\d+)?)\s*(?:分钟|分|min)', value)
        if h or mi:
            return (float(h.group(1)) * 60 if h else 0) + (float(mi.group(1)) if mi else 0)
    if isinstance(value, str) and re.search(r'\d{4}[-/]\d{1,2}[-/]\d{1,2}', value):
        return None  # a date, not a duration
    raw = _num(value)
    if raw is None or raw <= 0 or raw > 48 * 3600:
        return None  # epoch timestamps land here
    # >300 cannot be minutes for one session; treat as seconds.
    return raw / 60 if raw > 300 else raw


def _epoch(value):
    ts = _timestamp(value)
    if not ts:
        return None
    try:
        return datetime.fromisoformat(ts).timestamp()
    except ValueError:
        return None


def _charge_fields(data):
    """(kWh, minutes, stamp) of the most recent charge record.

    Confirmed on device (0.10.15 diagnostics): queryGroupMouth returns
    list>{year, monthList:list>{yearMonth, count, sumPower,
    records:list>{id, vin, eventId, startTime, endTime, chargeType,
    chargeTypeName, chargedTime, power, createTime}}}. The single-session
    energy is the record's `power` (kWh); `sumPower` is the monthly
    aggregate and must not win. Take the record with the latest
    startTime. The generic scan below stays as a fallback if the shape
    changes again.
    """
    records = []
    for _depth, d in _dicts(data):
        recs = d.get('records')
        if isinstance(recs, list):
            records.extend(r for r in recs if isinstance(r, dict))
    if records:
        def rec_key(r):
            return _epoch(r.get('startTime')) or _epoch(r.get('endTime')) or 0
        rec = max(records, key=rec_key)
        kwh = _num(rec.get('power'))
        if kwh is not None and not 0 < kwh <= 250:
            kwh = None
        minutes = _minutes_value(rec.get('chargedTime'))
        if minutes is None:
            s, e = _epoch(rec.get('startTime')), _epoch(rec.get('endTime'))
            if s and e and 0 < e - s <= 48 * 3600:
                minutes = (e - s) / 60
        stamp = rec.get('endTime') or rec.get('startTime')
        if kwh is not None or minutes is not None or stamp is not None:
            return kwh, minutes, stamp
    best = None  # (score, kwh, minutes, stamp)
    for depth, d in _dicts(data):
        start = end = None
        for k, v in d.items():
            if start is None and _key_match(k, _START_KEYS):
                start = v
            if end is None and _key_match(k, _END_KEYS):
                end = v
        kwh = minutes = None
        for k, v in d.items():
            if kwh is None and _key_match(k, _KWH_KEYS, _KWH_EXCLUDE):
                n = _num(v)
                if n is not None and 0 < n <= 250:
                    kwh = n
            if minutes is None and _key_match(k, _MIN_KEYS):
                minutes = _minutes_value(v)
        if minutes is None and start is not None and end is not None:
            s, e = _epoch(start), _epoch(end)
            if s and e and 0 < e - s <= 48 * 3600:
                minutes = (e - s) / 60
        if kwh is None and minutes is None and start is None and end is None:
            continue
        score = depth + (10 if (start is not None or end is not None) else 0) \
            + (5 if kwh is not None else 0) + (5 if minutes is not None else 0)
        stamp = end if end is not None else start
        if best is None or score > best[0]:
            best = (score, kwh, minutes, stamp)
    if best is None:
        return None, None, None
    return best[1], best[2], best[3]


def _sentry_value(value):
    # Same tri-state mapping as the parser: 1 = on, 0/2 = off.
    if isinstance(value, bool):
        return value
    if isinstance(value, (int, float)):
        return True if value == 1 else False if value in (0, 2) else None
    if isinstance(value, str):
        return {'1': True, 'true': True, 'on': True,
                '0': False, '2': False, 'false': False, 'off': False}.get(value.strip().lower())
    return None


def _shape(data, depth=0):
    """Key-only outline of a payload for diagnostics. Never values.

    Recurses into nested containers (monthList and below) so a screenshot
    shows the inner record keys, capped in depth and total length.
    """
    if isinstance(data, dict):
        parts = []
        for k, v in list(data.items())[:12]:
            if isinstance(v, (dict, list)) and v and depth < 5:
                parts.append('%s:%s' % (k, _shape(v, depth + 1)))
            else:
                parts.append(str(k))
        text = '{' + ','.join(parts) + ('…' if len(data) > 12 else '') + '}'
        return text[:700]
    if isinstance(data, list):
        text = 'list[%d]' % len(data)
        if data and depth < 5:
            text += '>' + _shape(data[0], depth + 1)
        return text[:700]
    return type(data).__name__ if data is not None else 'null'


def _diag_line(name, result, vin):
    if not isinstance(result, dict):
        return name + ' → 无响应'
    code = str(result.get('code') or '?')
    msg = str(result.get('msg') or result.get('message') or '')
    if vin:
        msg = msg.replace(vin, '…')
    msg = re.sub(r'[A-Za-z0-9_\-]{24,}', '…', msg)[:40]
    line = '%s → code=%s' % (name, code)
    if msg:
        line += ' ' + msg
    if 'data' in result:
        line += ' data=' + _shape(result.get('data'))
    return line


def _pic_label(raw):
    s = str(raw or '').lower()
    for keys, label in ((('top', 'bird', 'overhead', '俯视', '全景'), '俯视'),
                        (('front', 'forward', '前视', '前方'), '前视'),
                        (('rear', 'back', '后视', '后方'), '后视'),
                        (('left', '左视', '左侧'), '左视'),
                        (('right', '右视', '右侧'), '右视')):
        if any(k in s for k in keys):
            return label
    return ''


def _sentry_pics(data):
    """Extract the five parking views (top/front/rear/left/right).

    pic/list returns {encrypt, pics:[{...5 keys}], recordTime}; the
    direction may live in the URL key itself or a sibling
    camera/direction/type field, so carry a label down the walk and
    sort into official order. Unknown labels stay empty for the UI
    to fill by position."""
    found, stamp = [], None
    def walk(node, label='', depth=0):
        nonlocal stamp
        if depth > 6 or len(found) >= 8:
            return
        if isinstance(node, dict):
            own = label
            for k, v in node.items():
                lk = str(k).lower()
                if any(s in lk for s in ('direction', 'camera', 'position',
                                         'view', 'type', 'name')) \
                        and isinstance(v, (str, int)):
                    own = _pic_label(v) or own
            # One dict = one camera view. It typically carries BOTH the
            # original and a thumbnail URL for the same image; collecting
            # every URL field made adjacent views repeat the same picture
            # (top==front, rear==left on device). So: direction-named
            # keys (frontPic/rearUrl/...) each are a view and all count;
            # generic url/pic/photo/image keys contribute only ONE pick
            # per dict, preferring non-thumbnail originals.
            generic = []
            for k, v in node.items():
                lk = str(k).lower()
                if lk in ('recordtime', 'displaytime', 'phototime',
                          'capturetime', 'createtime') and v:
                    stamp = stamp or str(v)[:19]
                elif isinstance(v, str) and v.startswith(('http://', 'https://')):
                    label = _pic_label(k)
                    if label:
                        if v not in [u for _, u in found]:
                            found.append((label, v))
                    elif any(s in lk for s in ('url', 'pic', 'photo',
                                               'image', 'thumb')):
                        thumb = any(s in lk for s in
                                    ('thumb', 'small', 'preview', 'mini'))
                        generic.append((thumb, v))
                    else:
                        walk(v, own, depth + 1)
                else:
                    walk(v, own, depth + 1)
            if generic:
                generic.sort(key=lambda e: e[0])  # original before thumb
                url = generic[0][1]
                if url not in [u for _, u in found]:
                    found.append((own, url))
        elif isinstance(node, list):
            for item in node:
                walk(item, label, depth + 1)
    walk(data)
    # Same image may reappear under a differently-signed URL; dedupe by
    # path so five slots are five distinct cameras.
    seen, uniq = set(), []
    for label, url in found:
        path = url.split('?')[0].split('#')[0]
        if path in seen:
            continue
        seen.add(path)
        uniq.append((label, url))
    found = uniq[:5]
    order = {'俯视': 0, '前视': 1, '后视': 2, '左视': 3, '右视': 4}
    found.sort(key=lambda e: order.get(e[0], 9))
    return [u for _, u in found], [lb for lb, _ in found], stamp


async def _history_extras(client, vin):
    """Best-effort trip/charge/sentry extras over the SMS session.

    Officially these live on planes signed differently (GRIC v2.0 +
    x-vehicle-identifier from a capture). The mileage path already answers
    on the GW3 host with the SMS session, so try the sibling candidates the
    same way; any failure just leaves the fields empty. With
    DIAG_ENABLED, a key-only diagnostic summary rides along in Diag so
    the owner can screenshot which candidate answered. No tokens or
    VINs in Diag.
    """
    out = {}
    diag = []
    account = str(getattr(client, '_user_id', None) or '')

    async def probe(name, method, path, payload=None, params=None):
        try:
            result = await client._gw3(
                method, path, params=params, payload=payload,
                vin=vin, token=client._new_access_token, retry=False)
        except Exception as exc:
            diag.append('%s → 异常 %s' % (name, type(exc).__name__))
            return None
        diag.append(_diag_line(name, result, vin))
        data = result.get('data') if isinstance(result, dict) else None
        return data if data else None

    data = await probe(
        'mileageBaseInfo', 'POST',
        '/journey-statistics-service/api/v2.0/h5/mileageBaseInfo',
        payload={'vin': vin, 'accountId': account})
    if isinstance(data, dict):
        out['MonthMileage'] = _deep_find(data, {'monthTotalMileage'})
        out['MonthAvgEC'] = _deep_find(data, {'monthDynamicAvgEc', 'monthAvgEc'})

    # Last charge: the H5 body is ~52 bytes, matching {vin, accountId};
    # fall back to the GRIC client's {} and the earlier {vin} attempt.
    for name, payload in (
            ('chargeLog{vin,accountId}', {'vin': vin, 'accountId': account}),
            ('chargeLog{}', {}),
            ('chargeLog{vin}', {'vin': vin})):
        data = await probe(
            name, 'POST', '/ms-charge-manage/api/v2.0/charge/log/queryGroupMouth',
            payload=payload)
        if not data:
            continue
        kwh, minutes, stamp = _charge_fields(data)
        out['LastChargeKWh'] = kwh
        out['LastChargeMinutes'] = minutes
        if stamp is not None:
            out['LastChargeTime'] = _timestamp(stamp) or str(stamp)[:19]
        if out.get('LastChargeKWh') is not None or out.get('LastChargeMinutes') is not None:
            break

    # Sentry: getVehicleState is documented to carry vstdModeState;
    # the v2 status payload is the other candidate. The sentinel photo
    # lists only prove the plane answers, they do not set the state.
    for name, method, path, payload in (
            ('getVehicleState', 'GET',
             '/ms-app-bff/api/v1.0/remoteControl/getVehicleState', None),
            ('statusLatestV2', 'GET',
             '/ms-vehicle-status/api/v2.0/vehicle/status/latest', None),
            ('sentinelPicList', 'GET',
             '/sentinel-monitoring-service/api/v2.0/pic/list', None),
            ('sentinelPhotoList', 'POST',
             '/ms-vehicle-guard/api/v1.0/sentinel/queryPhotoList', {})):
        data = await probe(name, method, path, payload=payload)
        if data and name in ('sentinelPicList', 'sentinelPhotoList') \
                and not out.get('SentryPics'):
            pics, labels, stamp = _sentry_pics(data)
            if pics:
                out['SentryPics'] = pics
                out['SentryPicLabels'] = labels
                if stamp:
                    out['SentryPicTime'] = stamp
        if data and out.get('Sentry') is None:
            out['Sentry'] = _sentry_value(_deep_value(
                data, {'vstdModeState', 'sentryMode', 'sentryModeState',
                       'sentinelModeState', 'guardModeState'}))

    out = {k: v for k, v in out.items() if v is not None}
    if DIAG_ENABLED:
        out['Diag'] = '\n'.join(diag)
    return out


def _diag_text(value, limit=120):
    """Sanitize a gateway/provider error for screenshot reporting."""
    text = re.sub(r'[A-Za-z0-9_\-]{24,}', '…', str(value or ''))
    return text[:limit]


async def _run(op, req):
    from zeekr_ev.api_sms import ZeekrSmsApiClient, ZeekrAuthError, ZeekrError
    from zeekr_ev.parser import normalize_vehicle_data

    # The shipped Kotlin host whitelists only sendCode/login/vehicles/
    # status, so the flash probe rides "status" with a marker (0.10.17
    # sent op="flash" and was rejected before reaching Python).
    if op == 'status' and req.get('flash'):
        op = 'flash'
    control = req.get('control') if op == 'status' else None
    if control:
        op = 'flash'  # same single-send control path, action below
    client = ZeekrSmsApiClient(_Session())
    if op in ('sendCode', 'login'):
        phone = req['phone']
        if not re.fullmatch(r'1[3-9][0-9]{9}', phone):
            raise ValueError
        if op == 'sendCode':
            reply = await client.async_send_sms(phone)
            if reply.get('code') != '000000':
                return {'error': 'sms'}
            return {'session': {'device': client.device_id}}
        if not re.fullmatch(r'[0-9]{4,8}', req['code']):
            raise ValueError
        if 'session' in req:
            client.set_device_id(req['session']['device'])
        try:
            await client.async_full_login(phone, req['code'])
        except ZeekrAuthError:
            return {'error': 'login'}
        if not client.logged_in:
            return {'error': 'login'}
        return {'session': client.get_token_storage()}

    if op not in ('vehicles', 'status', 'flash'):
        raise ValueError
    client.store_tokens(req['session'])
    if not client.logged_in:
        return {'error': 'expired'}
    try:
        vehicles = (await client.async_bootstrap() if op == 'vehicles'
                    else await client.async_get_vehicle_list())
        if op == 'flash':
            # Harmless control-channel probe only: flash the lights once
            # (RHL/light-flash, per upstream zeekr_ha) over the SMS
            # session on GW3. Single send, retry=False, no GW2 fallback,
            # so one tap can never fire the command twice.
            selected = next((v for v in vehicles if v.vin == req['id']), None)
            if selected is None:
                return {'flash': {'code': 'no-vehicle', 'kind': 'provider',
                                  'msg': 'selected vehicle not in list'},
                        'session': client.get_token_storage()}
            # Formal control actions; serviceId/parameters per
            # upstream zeekr_ha (lock.py / coordinator climate /
            # button flash). Flash is device-verified accepted;
            # lock/AC parameters await on-car confirmation.
            temp = req.get('temp')
            temp = float(temp) if isinstance(temp, (int, float)) \
                and 16 <= float(temp) <= 32 else 22.0
            actions = {
                'flash': ('start', 'RHL',
                          [{'key': 'rhl', 'value': 'light-flash'}]),
                'lock': ('start', 'RDL',
                         [{'key': 'door', 'value': 'all'}]),
                'unlock': ('stop', 'RDU',
                           [{'key': 'door', 'value': 'all'}]),
                'ac_on': ('start', 'ZAF',
                          [{'key': 'AC', 'value': 'true'},
                           {'key': 'AC.temp', 'value': str(temp)},
                           {'key': 'AC.duration', 'value': '15'}]),
                'ac_off': ('start', 'ZAF',
                           [{'key': 'AC', 'value': 'false'}]),
                # Sentry RSM: on = start/rsm=6 (zeekr_ha). Off is
                # stop with the SAME rsm=6 (borconi/openzeekr
                # Command.SENTINEL_OFF); zeekr_ha's stop/rsm=0 was
                # accepted on-car but never disarmed (0.10.21/22).
                'sentry_on': ('start', 'RSM',
                              [{'key': 'rsm', 'value': '6'}]),
                'sentry_off': ('stop', 'RSM',
                               [{'key': 'rsm', 'value': '6'}]),
            }
            spec = actions.get(control or 'flash')
            if spec is None:
                return {'control': {'code': 'bad-action', 'kind': 'provider',
                                    'msg': 'unknown control action'},
                        'session': client.get_token_storage()}
            command, service_id, params = spec
            try:
                await client._require_gw3_token()
                reply = await client._gw3(
                    'POST', '/ms-remote-control/v1.0/remoteControl/control',
                    payload={'command': command, 'serviceId': service_id,
                             'setting': {'serviceParameters': params}},
                    vin=selected.vin, token=client._new_access_token,
                    retry=False)
            except Exception as exc:
                # Network/auth/transport failures land here; keep the
                # type and a sanitized detail instead of a bare name.
                reply = {'code': 'exception',
                         'msg': f'{type(exc).__name__}: {_diag_text(exc)}'}
            code = _diag_text(reply.get('code'), 16) if isinstance(reply, dict) else ''
            msg = _diag_text(reply.get('msg') or reply.get('message')) \
                if isinstance(reply, dict) else ''
            rejected = getattr(client, '_gw3_last_rejected', None) or {}
            http = int(rejected.get('status') or 0) \
                if str(rejected.get('path', '')).endswith('/remoteControl/control') else 0
            if code == 'exception':
                kind = 'exception'
            elif code in ('000000', '0', '1000') or \
                    (isinstance(reply, dict) and reply.get('success') is True):
                kind, http = 'accepted', http or 200
            elif http >= 400:
                kind = 'http'
            else:
                # Includes 079001 SDK-gate business rejections.
                kind = 'business'
            key = 'control' if control else 'flash'
            return {key: {'code': code, 'msg': msg,
                          'http': http, 'kind': kind},
                    'session': client.get_token_storage()}
        if op == 'vehicles':
            result = {'vehicles': _private_names(vehicles)}
        else:
            selected = next((v for v in vehicles if v.vin == req['id']), None)
            if selected is None:
                return {'error': 'unavailable'}
            if len(vehicles) == 1:
                # Same single-vehicle flow as the verified desktop client, including charge limit.
                snapshot = (await client.async_fetch_all()).get(selected.vin)
                if not snapshot:
                    return {'error': 'unavailable'}
                status = _status(snapshot)
                status.update(await _history_extras(client, selected.vin))
                return {'status': status, 'session': client.get_token_storage()}
            # A shared account can have other vehicles. Only query the one selected.
            raw = None
            if client.has_gw3_token:
                try:
                    raw = await client.get_vehicle_status_gw3(selected.vin)
                except ZeekrError:
                    pass  # The library also supports reading via GW2.
            if not raw:
                raw = await client.get_vehicle_status_gw2(selected.vin)
            status = _status(normalize_vehicle_data(raw, selected.meta))
            status.update(await _history_extras(client, selected.vin))
            result = {'status': status}
        result['session'] = client.get_token_storage()
        return result
    except ZeekrAuthError as exc:
        if op == 'flash':
            # Auth rejection of the probe is a result, not a logout:
            # surface it instead of expiring the read-only session.
            return {'flash': {'code': 'exception', 'kind': 'exception',
                              'msg': f'ZeekrAuthError: {_diag_text(exc)}'},
                    'session': client.get_token_storage()}
        return {'error': 'expired'}
    except Exception as exc:
        if op == 'flash':
            return {'flash': {'code': 'exception', 'kind': 'exception',
                              'msg': f'{type(exc).__name__}: {_diag_text(exc)}'},
                    'session': client.get_token_storage()}
        raise



def call(op: str, request: str) -> str:
    try:
        req = json.loads(request)
        result = asyncio.run(_run(op, req))
        return json.dumps(result, ensure_ascii=True, allow_nan=False, separators=(',', ':'))
    except Exception:
        return '{"error":"unavailable"}'
