package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func TestPatchDoorRotations(t *testing.T) {
	doc := map[string]any{"nodes": []any{
		map[string]any{"name": "Body"},
		map[string]any{"name": "Door_LF"},
		map[string]any{"name": "Glass_LF"},
		map[string]any{"name": "Door_RB"},
	}}
	encoded, _ := json.Marshal(doc)
	for len(encoded)%4 != 0 {
		encoded = append(encoded, ' ')
	}
	glb := make([]byte, 20+len(encoded))
	binary.LittleEndian.PutUint32(glb, 0x46546c67)
	binary.LittleEndian.PutUint32(glb[4:], 2)
	binary.LittleEndian.PutUint32(glb[8:], uint32(len(glb)))
	binary.LittleEndian.PutUint32(glb[12:], uint32(len(encoded)))
	binary.LittleEndian.PutUint32(glb[16:], 0x4e4f534a)
	copy(glb[20:], encoded)

	out, err := patchDoorRotations(glb, map[string]bool{"LF": true, "RB": false})
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint32(out[8:])) != len(out) {
		t.Fatal("length header mismatch")
	}
	jsonLen := int(binary.LittleEndian.Uint32(out[12:]))
	var got map[string]any
	if err := json.Unmarshal(out[20:20+jsonLen], &got); err != nil {
		t.Fatal(err)
	}
	nodes := got["nodes"].([]any)
	rot := nodes[1].(map[string]any)["rotation"].([]any)
	angle := 2 * math.Atan2(rot[1].(float64), rot[3].(float64))
	if math.Abs(angle+doorOpenAngle) > 1e-9 {
		t.Fatalf("left door angle %v, want %v", angle, -doorOpenAngle)
	}
	if _, err := patchDoorRotations(glb[:20], map[string]bool{}); err == nil {
		t.Fatal("expected error for truncated glb")
	}
}

func TestPatchDoorRotationsBasePi(t *testing.T) {
	doc := map[string]any{"nodes": []any{
		map[string]any{"name": "Door_LF", "rotation": []float64{0, 1, 0, 0}, "children": []float64{1}},
		map[string]any{"name": "Glass_LF", "rotation": []float64{0, 1, 0, 0}},
	}}
	encoded, _ := json.Marshal(doc)
	for len(encoded)%4 != 0 {
		encoded = append(encoded, ' ')
	}
	glb := make([]byte, 20+len(encoded))
	binary.LittleEndian.PutUint32(glb, 0x46546c67)
	binary.LittleEndian.PutUint32(glb[8:], uint32(len(glb)))
	binary.LittleEndian.PutUint32(glb[12:], uint32(len(encoded)))
	binary.LittleEndian.PutUint32(glb[16:], 0x4e4f534a)
	copy(glb[20:], encoded)
	for i := 0; i < 2; i++ { // idempotent re-patch
		out, err := patchDoorRotations(glb, map[string]bool{"LF": true})
		if err != nil {
			t.Fatal(err)
		}
		glb = out
	}
	jsonLen := int(binary.LittleEndian.Uint32(glb[12:]))
	var got map[string]any
	if err := json.Unmarshal(glb[20:20+jsonLen], &got); err != nil {
		t.Fatal(err)
	}
	nodes := got["nodes"].([]any)
	rot := nodes[0].(map[string]any)["rotation"].([]any)
	angle := 2 * math.Atan2(rot[1].(float64), rot[3].(float64))
	if math.Abs(angle-(math.Pi-doorOpenAngle)) > 1e-9 {
		t.Fatalf("door angle %v, want pi-%v", angle, doorOpenAngle)
	}
	grot := nodes[1].(map[string]any)["rotation"].([]any)
	if grot[1].(float64) != 1 || grot[3].(float64) != 0 {
		t.Fatalf("glass child must not be rotated: %v", grot)
	}
}
