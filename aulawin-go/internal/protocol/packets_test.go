package protocol

import "testing"

func TestParseIdentify(t *testing.T) {
	p := make([]byte, PayloadSize)
	p[0] = CmdIdentify
	raw := "A,B,C,D,SI2825HEARGB,V1_02_03"
	copy(p[5:], raw)
	p[4] = byte(5 + len(raw))

	id, err := ParseIdentify(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id.Product != "SI2825HEARGB" {
		t.Fatalf("product = %q, want SI2825HEARGB", id.Product)
	}
	if id.Version != "1.02.03" {
		t.Fatalf("version = %q, want 1.02.03", id.Version)
	}
}

func TestParseInfo(t *testing.T) {
	p := make([]byte, PayloadSize)
	p[0] = CmdInfo
	p[8] = 0       // not charging
	p[9] = 85      // 85%
	p[10] = 0      // USB
	p[14] = 1      // SOCD
	p[17] = 0x1F   // anyKeyCal + customLight + moreSwitch + pollRate + deadband
	p[18] = 0x01   // highPrecision
	p[20] = 0x05   // disableWin + disableAltF4
	p[22] = 0x00   // NKRO

	info, err := ParseInfo(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Battery != 85 || info.TriModeName != "USB" {
		t.Fatalf("unexpected battery/trimode: %+v", info)
	}
	if !info.Capabilities.SOCD || !info.Capabilities.CustomLight || !info.Capabilities.Deadband || !info.Capabilities.HighPrecision {
		t.Fatalf("unexpected capabilities: %+v", info.Capabilities)
	}
	if !info.WinLock.DisableWin || info.WinLock.DisableShiftTab || !info.WinLock.DisableAltF4 || info.WinLock.DisableAltTab {
		t.Fatalf("unexpected winlock: %+v", info.WinLock)
	}
}

func TestLightRoundTrip(t *testing.T) {
	in := LightConfig{
		Mode:       2,
		Brightness: 4,
		Speed:      3,
		Foreground: RGB{255, 64, 128},
		Background: RGB{10, 20, 30},
		Direction:  1,
		FullColor:  true,
		PowerOn:    true,
	}
	pkt := BuildSetLight(in, false)
	if pkt[0] != CmdLight || pkt[16] != 0 {
		t.Fatalf("expected cmd 0x07 and power=0 (ON), got cmd=0x%02X power=%d", pkt[0], pkt[16])
	}
	out, err := ParseLight(pkt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != in {
		t.Fatalf("roundtrip mismatch:\n got  %+v\n want %+v", out, in)
	}
}

func TestBuildSetAnyTrigger(t *testing.T) {
	// Key index 46 (W): row = 46/22 = 2, col = 46%22 = 2 -> body[3] |= 1<<2 = 0x04 -> pkt[8] = 0x04
	pkt := BuildSetAnyTrigger(TriggerModeRTSeparate, []int{46}, 0x012C, 0x001E, 0x0028)
	if pkt[0] != CmdTrigger || pkt[4] != 0x18 || pkt[5] != TriggerModeRTSeparate {
		t.Fatalf("bad header: %x", pkt[:6])
	}
	if pkt[5+1+2] != 0x04 {
		t.Fatalf("bitmask at col 2 = 0x%02X, want 0x04", pkt[8])
	}
	if pkt[5+0x17] != 0x2C || pkt[5+0x1B] != 0x01 {
		t.Fatalf("travel split bytes mismatch: lo=0x%02X hi=0x%02X", pkt[5+0x17], pkt[5+0x1B])
	}
	if pkt[5+0x19] != 0x1E || pkt[5+0x1A] != 0x28 {
		t.Fatalf("interval bytes mismatch: int1=0x%02X int2=0x%02X", pkt[5+0x19], pkt[5+0x1A])
	}
}

func TestParseTravelSample(t *testing.T) {
	p := make([]byte, PayloadSize)
	p[0] = CmdTrigger
	p[5] = 0x01
	p[6] = 2    // row
	p[7] = 2    // col -> index 46
	p[8] = 0x90 // LE low
	p[9] = 0x01 // LE high -> 0x0190 = 400
	s, ok := ParseTravelSample(p, 0.01)
	if !ok || s.KeyIndex != 46 || s.RawDepth != 400 || s.DepthMM != 4.0 {
		t.Fatalf("unexpected sample: %+v ok=%v", s, ok)
	}
}

func TestPaginationSizes(t *testing.T) {
	lightPkts := BuildSetCustomLightPackets(0, map[int]RGB{22: {255, 0, 0}})
	if len(lightPkts) != 8 || lightPkts[7][4] != 18 {
		t.Fatalf("expected 8 custom light packets (last len 18), got %d (last=%d)", len(lightPkts), lightPkts[len(lightPkts)-1][4])
	}
	dbPkts := BuildSetDeadbandPackets(map[int]Deadband{22: {10, 10}})
	if len(dbPkts) != 5 || dbPkts[4][4] != 32 {
		t.Fatalf("expected 5 deadband packets (last len 32), got %d (last=%d)", len(dbPkts), dbPkts[len(dbPkts)-1][4])
	}
}
