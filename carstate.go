package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 7X model + dynamic doors without touching the shipped dex (the host
// class is R8-obfuscated and its Reset is inlined into the module
// dispatch, so a replacement host class cannot be swapped in by
// base-replacement packaging). Instead Go owns the model file the
// existing host already loads:
//
//   - The host previews no_backup/local-model.glb when present, else
//     the cached 001 model. For a 7X vehicle Go downloads the 7X GLB
//     at runtime (verified size + SHA-256, cached in PathUserData,
//     never bundled or committed) and installs it as local-model.glb
//     before the stage is created. For 001 it removes a 7X install.
//   - Door state is encoded as Door_*/Glass_* node rotations inside
//     the installed GLB. The viewer polls /model.glb, reads those
//     rotations and animates the doors; a changed node signature
//     (model switch) reloads the viewer.
//
// HOME is the app files dir on Android (set by the MyGo host), so
// no_backup is its sibling.
const (
	model001Bytes = 4597592 // zeekr001_2025.glb, host-verified size
	model7XBytes  = 8540552
	model7XDigest = "b35c01f5ea3f47415ce3d201a99f4d716459fc1e2a9dbcb356d81f521edafbec"
	doorOpenAngle = 0.72 // ~41 degrees, matches viewer.js
)

var model7XURLs = []string{
	"https://raw.githubusercontent.com/tufeikafei/zeekr-7x-card/main/zeekr-7x-glacier-v213.glb",
	"https://cdn.jsdelivr.net/gh/tufeikafei/zeekr-7x-card@main/zeekr-7x-glacier-v213.glb",
}

func openFlag(p *bool) bool { return p != nil && *p }

func noBackupDir() string {
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}
	return filepath.Join(home, "..", "no_backup")
}

func (a *app) carCachePath() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "zeekr-7x.glb")
}

// prepareCarModel reports whether the stage may be created now. For
// 7X it installs the cached model first, downloading it in the
// background on first use (hero stays white meanwhile).
func (a *app) prepareCarModel() bool {
	nb := noBackupDir()
	if nb == "" {
		return true
	}
	imported := filepath.Join(nb, "local-model.glb")
	marker := filepath.Join(nb, "car-model.txt")
	if !a.is7X() {
		// 001 uses the host's original cached model
		// (zeekr001_2025.glb). The official-site model installed
		// by 0.11.16-0.11.20 fails to render on device and the
		// marker-gated removal in 0.11.21 did not clear it, so
		// 0.11.22 force-clears the imported slot once,
		// unconditionally, plus any truncated original cache
		// (the host writes downloads in place, so an interrupted
		// fetch leaves a partial file it then previews forever).
		// The host re-downloads the verified original when the
		// cache is absent or the wrong size.
		reset := filepath.Join(nb, "model-reset-0.11.22.done")
		if _, err := os.Stat(reset); err != nil {
			_ = os.Remove(imported)
			_ = os.Remove(marker)
			_ = os.Remove(filepath.Join(nb, "001-0e95127f.glb"))
			_ = os.WriteFile(reset, []byte("done"), 0o600)
		} else {
			removeInstalledModel(imported, marker)
			if st, err := os.Stat(filepath.Join(nb, "001-0e95127f.glb")); err == nil && st.Size() != model001Bytes {
				_ = os.Remove(filepath.Join(nb, "001-0e95127f.glb"))
			}
		}
		return true
	}
	cache := a.carCachePath()
	if cache == "" {
		return true
	}
	if st, err := os.Stat(cache); err != nil || st.Size() != model7XBytes {
		if !a.carDownloading {
			a.carDownloading = true
			c := ui.Current()
			go func() {
				download7X(cache)
				c.Post(func() {
					a.carDownloading = false
					a.redraw()
				})
			}()
		}
		return false
	}
	a.installCarModel(cache, imported, marker)
	return true
}

func download7X(cache string) {
	for _, url := range model7XURLs {
		if fetchVerified7X(url, cache) {
			return
		}
	}
}

func fetchVerified7X(url, cache string) bool {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return false
	}
	defer resp.Body.Close()
	tmp := cache + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return false
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, model7XBytes+1))
	f.Close()
	if err != nil || n != model7XBytes || hex.EncodeToString(h.Sum(nil)) != model7XDigest {
		_ = os.Remove(tmp)
		return false
	}
	return os.Rename(tmp, cache) == nil
}

// installCarModel writes the cached GLB with current door rotations
// to the host's imported-model slot, atomically.
func (a *app) installCarModel(cache, imported, marker string) {
	data, err := os.ReadFile(cache)
	if err != nil {
		return
	}
	a.installCarModelBytes(data, imported, marker, "7x")
}

func (a *app) installCarModelBytes(data []byte, imported, marker, tag string) {
	patched, err := patchDoorRotations(data, a.doorOpen())
	if err != nil {
		patched = data
	}
	tmp := imported + ".part"
	if os.WriteFile(tmp, patched, 0o600) == nil && os.Rename(tmp, imported) == nil {
		_ = os.WriteFile(marker, []byte(tag), 0o600)
	}
}

func (a *app) doorOpen() map[string]bool {
	return map[string]bool{
		"LF": openFlag(a.status.DoorFL),
		"RF": openFlag(a.status.DoorFR),
		"LB": openFlag(a.status.DoorRL),
		"RB": openFlag(a.status.DoorRR),
	}
}

// publishCarState re-installs the model file with fresh door
// rotations after a status refresh; the viewer poll animates to
// them. Also writes car-state.json for a future rebuilt host.
func (a *app) publishCarState() {
	a.carSeq++
	model := "001"
	if a.is7X() {
		model = "7x"
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		st := map[string]any{
			"model": model, "seq": a.carSeq,
			"fl": openFlag(a.status.DoorFL), "fr": openFlag(a.status.DoorFR),
			"rl": openFlag(a.status.DoorRL), "rr": openFlag(a.status.DoorRR),
		}
		if data, err := json.Marshal(st); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "car-state.json"), data, 0o600)
		}
	}
	nb := noBackupDir()
	if nb == "" {
		return
	}
	if a.is7X() {
		if cache := a.carCachePath(); cache != "" {
			if st, err := os.Stat(cache); err == nil && st.Size() == model7XBytes {
				a.installCarModel(cache, filepath.Join(nb, "local-model.glb"), filepath.Join(nb, "car-model.txt"))
			}
		}
		return
	}
	// 001 original model has no door nodes; nothing to publish.
	removeInstalledModel(filepath.Join(nb, "local-model.glb"), filepath.Join(nb, "car-model.txt"))
}

// removeInstalledModel deletes a model file we installed earlier
// (tagged 7x or 001mi*), leaving user-imported models untouched.
func removeInstalledModel(imported, marker string) {
	tag, err := os.ReadFile(marker)
	if err != nil {
		return
	}
	s := string(tag)
	if s == "7x" || (len(s) >= 5 && s[:5] == "001mi") {
		_ = os.Remove(imported)
		_ = os.Remove(marker)
	}
}

// patchDoorRotations sets Door_*/Glass_* node Y rotations in a GLB
// (left doors negative, right positive; front of car is -Z and doors
// extend +Z from the hinge). Returns an error when the model has no
// door nodes, so callers can keep the original bytes.
func patchDoorRotations(glb []byte, open map[string]bool) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb) != 0x46546c67 {
		return nil, errNoDoors
	}
	jsonLen := int(binary.LittleEndian.Uint32(glb[12:]))
	if 20+jsonLen > len(glb) {
		return nil, errNoDoors
	}
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+jsonLen], &doc); err != nil {
		return nil, err
	}
	nodes, _ := doc["nodes"].([]any)
	// Glass_* that are children of a Door_* follow the door; rotating
	// them again would double the angle (official 001 model).
	doorChild := map[int]bool{}
	var mark func(i int)
	mark = func(i int) {
		if i < 0 || i >= len(nodes) || doorChild[i] {
			return
		}
		doorChild[i] = true
		node, _ := nodes[i].(map[string]any)
		kids, _ := node["children"].([]any)
		for _, k := range kids {
			if f, ok := k.(float64); ok {
				mark(int(f))
			}
		}
	}
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		if name, _ := node["name"].(string); len(name) == 7 && name[:5] == "Door_" {
			kids, _ := node["children"].([]any)
			for _, k := range kids {
				if f, ok := k.(float64); ok {
					mark(int(f))
				}
			}
		}
	}
	found := false
	for idx, raw := range nodes {
		node, _ := raw.(map[string]any)
		name, _ := node["name"].(string)
		if len(name) == 8 && name[:6] == "Glass_" && doorChild[idx] {
			continue
		}
		if !((len(name) == 7 && name[:5] == "Door_") || (len(name) == 8 && name[:6] == "Glass_")) {
			continue
		}
		key := name[len(name)-2:]
		isOpen, ok := open[key]
		if !ok {
			continue
		}
		found = true
		angle := 0.0
		if isOpen {
			angle = doorOpenAngle
			if key[0] == 'L' {
				angle = -angle
			}
		}
		// Preserve the node's base Y rotation (official 001 doors
		// sit at 180 degrees): canonical base is the nearest
		// multiple of pi, so re-patching an already-open door is
		// idempotent. Final = base quaternion x delta Y rotation.
		base := 0.0
		if rot, ok := node["rotation"].([]any); ok && len(rot) == 4 {
			qy, _ := rot[1].(float64)
			qw, _ := rot[3].(float64)
			base = math.Round(2*math.Atan2(qy, qw)/math.Pi) * math.Pi
		}
		total := base + angle
		node["rotation"] = []float64{0, math.Sin(total / 2), 0, math.Cos(total / 2)}
	}
	if !found {
		return nil, errNoDoors
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(encoded)%4 != 0 {
		encoded = append(encoded, ' ')
	}
	rest := glb[20+jsonLen:]
	out := make([]byte, 0, 20+len(encoded)+len(rest))
	out = append(out, glb[:12]...)
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], uint32(len(encoded)))
	out = append(out, word[:]...)
	out = append(out, glb[16:20]...)
	out = append(out, encoded...)
	out = append(out, rest...)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out, nil
}

var errNoDoors = &doorError{"no door nodes"}

type doorError struct{ s string }

func (e *doorError) Error() string { return e.s }
