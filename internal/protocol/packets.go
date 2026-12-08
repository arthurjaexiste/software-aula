package protocol

import (
	"fmt"
	"math"
	"strings"
)

func newPayload() []byte {
	return make([]byte, PayloadSize)
}

// BuildIdentify builds CMD 0x0D request.
func BuildIdentify() []byte {
	p := newPayload()
	p[0] = CmdIdentify
	return p
}

// ParseIdentify parses CMD 0x0D response (wmIndex.js:2297-2307).
func ParseIdentify(p []byte) (Identity, error) {
	if len(p) < 6 || p[0] != CmdIdentify {
		return Identity{}, fmt.Errorf("invalid identify response")
	}
	end := int(p[4])
	if end <= 5 || end > len(p) {
		// Defensive fallback: scan up to first trailing run of NULs or end of payload.
		end = len(p)
	}
	raw := string(p[5:end])
	raw = strings.TrimRight(raw, "\x00")
	parts := strings.Split(raw, ",")
	id := Identity{
		Raw:      raw,
		IsDongle: strings.Contains(raw, "dongle"),
	}
	if len(parts) > 4 {
		id.Product = strings.TrimSpace(parts[4])
	}
	if len(parts) > 5 {
		v := parts[5]
		var cleaned strings.Builder
		for i := 0; i < len(v); i++ {
			c := v[i]
			if c <= 0x08 || (c >= 0x0E && c <= 0x1F) {
				continue
			}
			cleaned.WriteByte(c)
		}
		vs := strings.ReplaceAll(cleaned.String(), "V", "")
		vs = strings.ReplaceAll(vs, "_", ".")
		id.Version = strings.TrimSpace(vs)
	}
	return id, nil
}

// BuildInfo builds CMD 0x01 request (info / heartbeat).
func BuildInfo() []byte {
	p := newPayload()
	p[0] = CmdInfo
	return p
}

// ParseInfo parses CMD 0x01 response (agreement.js:43-54).
func ParseInfo(p []byte) (DeviceInfoState, error) {
	if len(p) < 23 || p[0] != CmdInfo {
		return DeviceInfoState{}, fmt.Errorf("invalid info response (len=%d)", len(p))
	}
	// payload slice(5, 0x17) -> p[5..22]
	flags1 := p[17] // slice[12]
	flags2 := p[18] // slice[13]
	other := p[20]  // slice[15]
	musicOn := p[21]
	keyMode := p[22]

	tri := p[10]
	triName := "USB"
	if tri == 1 {
		triName = "2.4G"
	} else if tri != 0 {
		triName = fmt.Sprintf("Mode %d", tri)
	}

	return DeviceInfoState{
		ModeByte:    p[1],
		TriMode:     tri,
		TriModeName: triName,
		Charging:    p[8] == 1,
		Battery:     p[9],
		Capabilities: Capabilities{
			SOCD:              p[14] == 1,
			AnyKeyCalibration: flags1&0x01 != 0,
			CustomLight:       flags1&0x02 != 0,
			MoreSwitch:        flags1&0x04 != 0,
			PollRate:          flags1&0x08 != 0,
			Deadband:          flags1&0x10 != 0,
			MusicRhythm:       flags1&0x20 != 0,
			NKROSwitch:        flags1&0x80 != 0,
			HighPrecision:     flags2&0x01 != 0,
			GamePad:           flags2&0x04 != 0,
			RapidStop:         flags2&0x08 != 0,
			ReleaseKeyRT:      flags2&0x10 != 0,
		},
		WinLock:       ParseWinLock(other),
		MusicRhythmOn: musicOn == 1,
		Is6KeyMode:    keyMode&0x01 != 0,
	}, nil
}

// BuildLightList builds CMD 0x0A (main) or 0x02 (side).
func BuildLightList(side bool) []byte {
	p := newPayload()
	if side {
		p[0] = CmdSideLightList
	} else {
		p[0] = CmdLightList
	}
	return p
}

// ParseLightList parses CMD 0x0A / 0x02 response (agreement.js:55-78).
func ParseLightList(p []byte) (LightCaps, error) {
	if len(p) < 9 || (p[0] != CmdLightList && p[0] != CmdSideLightList) {
		return LightCaps{}, fmt.Errorf("invalid light list response")
	}
	n := int(p[4])
	if n < 4 || 5+n > len(p) {
		return LightCaps{}, fmt.Errorf("light list payload too short (n=%d)", n)
	}
	data := p[5 : 5+n]
	modes := make([]int, n-4)
	for i := 0; i < n-4; i++ {
		modes[i] = int(data[i])
	}
	return LightCaps{
		Modes:         modes,
		MaxSpeed:      data[n-2],
		MaxBrightness: data[n-1],
	}, nil
}

// BuildGetLight builds CMD 0x07/0x08 read request.
func BuildGetLight(side bool) []byte {
	p := newPayload()
	if side {
		p[0] = CmdSideLight
	} else {
		p[0] = CmdLight
	}
	p[1] = 0x01
	return p
}

// BuildSetLight builds CMD 0x07/0x08 write request (agreement.js:563-570).
func BuildSetLight(cfg LightConfig, side bool) []byte {
	p := newPayload()
	if side {
		p[0] = CmdSideLight
	} else {
		p[0] = CmdLight
	}
	p[1] = 0x00
	p[4] = 0x0E
	p[5] = cfg.Mode
	p[6] = cfg.Brightness
	p[7] = cfg.Speed
	p[8] = cfg.Foreground.R
	p[9] = cfg.Foreground.G
	p[10] = cfg.Foreground.B
	p[11] = cfg.Background.R
	p[12] = cfg.Background.G
	p[13] = cfg.Background.B
	p[14] = cfg.Direction
	if cfg.FullColor {
		p[15] = 0x01
	}
	if !cfg.PowerOn {
		p[16] = 0x01 // Inverted on wire: 0=ON, 1=OFF
	}
	return p
}

// ParseLight parses CMD 0x07 / 0x08 response (agreement.js:79-84).
func ParseLight(p []byte) (LightConfig, error) {
	if len(p) < 17 || (p[0] != CmdLight && p[0] != CmdSideLight) {
		return LightConfig{}, fmt.Errorf("invalid light response")
	}
	dir := p[14]
	if dir >= 6 {
		dir = 0
	}
	return LightConfig{
		Mode:       p[5],
		Brightness: p[6],
		Speed:      p[7],
		Foreground: RGB{R: p[8], G: p[9], B: p[10]},
		Background: RGB{R: p[11], G: p[12], B: p[13]},
		Direction:  dir,
		FullColor:  p[15] == 1,
		PowerOn:    p[16] == 0, // 0=ON, 1=OFF
	}, nil
}

// BuildGetCustomLightSlot builds CMD 0x09 sub 0x20.
func BuildGetCustomLightSlot() []byte {
	p := newPayload()
	p[0] = CmdCustomLight
	p[1] = 0x20
	return p
}

// BuildGetCustomLight builds CMD 0x09 read for slot 0 (0x80) or slot 1 (0x81).
func BuildGetCustomLight(slot int) []byte {
	p := newPayload()
	p[0] = CmdCustomLight
	if slot == 0 {
		p[1] = 0x80
	} else {
		p[1] = 0x81
	}
	return p
}

// BuildSetCustomLightPackets builds the 8 paginated CMD 0x09 write packets (agreement.js:590-613).
func BuildSetCustomLightPackets(slot int, colors map[int]RGB) [][]byte {
	raw := make([]byte, MaxKeys*3) // 396 bytes = 0x18C
	for idx, c := range colors {
		if idx >= 0 && idx < MaxKeys {
			raw[3*idx] = c.R
			raw[3*idx+1] = c.G
			raw[3*idx+2] = c.B
		}
	}
	const chunk = 0x36 // 54 bytes = 18 keys per packet
	numPages := (len(raw) + chunk - 1) / chunk
	packets := make([][]byte, 0, numPages)
	for page := 0; page < numPages; page++ {
		start := page * chunk
		end := start + chunk
		if end > len(raw) {
			end = len(raw)
		}
		p := newPayload()
		p[0] = CmdCustomLight
		p[1] = uint8(slot & 0x01)
		p[2] = uint8((page >> 8) & 0xFF)
		p[3] = uint8(page & 0xFF)
		p[4] = uint8(end - start)
		copy(p[5:], raw[start:end])
		packets = append(packets, p)
	}
	return packets
}

// BuildReadMaxTriggerTravel builds CMD 0x21 sub 0x04.
func BuildReadMaxTriggerTravel() []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	p[5] = 0x04
	return p
}

// ParseMaxTriggerTravel parses CMD 0x21 sub 0x04 response (agreement.js:185-189).
func ParseMaxTriggerTravel(p []byte, highPrecision bool, company string) (TriggerSpec, error) {
	if len(p) < 11 || p[0] != CmdTrigger || p[5] != 0x04 {
		return TriggerSpec{}, fmt.Errorf("invalid max trigger travel response")
	}
	rawUnit := p[7]
	if rawUnit == 0 {
		rawUnit = 10
	}
	div := 100.0
	if highPrecision {
		div = 1000.0
	}
	unit := float64(rawUnit) / div
	maxTravel := uint16(p[9])<<8 | uint16(p[6])
	minTravel := uint16(p[10])
	if minTravel == 0 {
		switch {
		case math.Abs(unit-0.04) < 1e-6:
			if company == "suoai" {
				minTravel = 2
			} else {
				minTravel = 3
			}
		case math.Abs(unit-0.1) < 1e-6, math.Abs(unit-0.08) < 1e-6:
			minTravel = 1
		}
	}
	return TriggerSpec{
		MaxTravel: maxTravel,
		MinTravel: minTravel,
		UnitMM:    unit,
		MaxMM:     math.Round(float64(maxTravel)*unit*1000) / 1000,
		MinMM:     math.Round(float64(minTravel)*unit*1000) / 1000,
	}, nil
}

// BuildReadKeyTrigger builds CMD 0x21 sub 0x05 for a single matrix key index.
func BuildReadKeyTrigger(index int) []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	p[5] = 0x05
	p[6] = uint8(index / MatrixCols)
	p[7] = uint8(index % MatrixCols)
	return p
}

// ParseKeyTrigger parses CMD 0x21 sub 0x05 response (agreement.js:385).
func ParseKeyTrigger(index int, p []byte) (KeyTrigger, error) {
	if len(p) < 15 || p[0] != CmdTrigger || p[5] != 0x05 {
		return KeyTrigger{}, fmt.Errorf("invalid key trigger response")
	}
	return KeyTrigger{
		Index:     index,
		Mode:      p[6],
		Travel:    uint16(p[11])<<8 | uint16(p[7]),
		Interval1: uint16(p[13])<<8 | uint16(p[9]),
		Interval2: uint16(p[14])<<8 | uint16(p[10]),
	}, nil
}

// BuildSetAnyTrigger builds CMD 0x21 actuation/RT write packet (agreement.js:691-702).
// Note: preserves wire quirk buf[4] = 0x18 while copying 31 bytes (0x1F) at offset 5..35.
func BuildSetAnyTrigger(mode uint8, indices []int, travel, interval1, interval2 uint16) []byte {
	var body [0x1F]byte
	body[0] = mode
	for _, idx := range indices {
		if idx < 0 || idx >= MaxKeys {
			continue
		}
		row := idx / MatrixCols
		col := idx % MatrixCols
		body[col+1] |= 1 << uint(row)
	}
	body[0x17] = uint8(travel & 0xFF)
	body[0x18] = uint8(travel & 0xFF)
	body[0x19] = uint8(interval1 & 0xFF)
	body[0x1A] = uint8(interval2 & 0xFF)
	body[0x1B] = uint8((travel >> 8) & 0xFF)
	body[0x1C] = uint8((travel >> 8) & 0xFF)
	body[0x1D] = uint8((interval1 >> 8) & 0xFF)
	body[0x1E] = uint8((interval2 >> 8) & 0xFF)

	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	copy(p[5:], body[:])
	return p
}

// BuildResetTrigger builds CMD 0x21 sub 0x06.
func BuildResetTrigger() []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	p[5] = 0x06
	return p
}

// BuildOpenTriggerTest builds CMD 0x21 sub 0x02 (live travel depth monitor).
func BuildOpenTriggerTest(indices []int) []byte {
	var mask [MatrixCols]byte
	if len(indices) == 0 {
		// Enable all 6x22 positions if no list provided.
		for i := range mask {
			mask[i] = 0x3F
		}
	} else {
		for _, idx := range indices {
			if idx >= 0 && idx < MaxKeys {
				mask[idx%MatrixCols] |= 1 << uint(idx/MatrixCols)
			}
		}
	}
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	p[5] = 0x02
	copy(p[6:], mask[:])
	return p
}

// BuildCloseTriggerTest builds CMD 0x21 sub 0x03.
func BuildCloseTriggerTest() []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x18
	p[5] = 0x03
	return p
}

// ParseTravelSample parses CMD 0x21 sub 0x01 live travel report (agreement.js:182-184).
func ParseTravelSample(p []byte, unitMM float64) (TravelSample, bool) {
	if len(p) < 10 || p[0] != CmdTrigger || p[5] != 0x01 {
		return TravelSample{}, false
	}
	row := p[6]
	col := p[7]
	depth := uint16(p[9])<<8 | uint16(p[8]) // Little-Endian!
	return TravelSample{
		Row:      row,
		Col:      col,
		KeyIndex: int(row)*MatrixCols + int(col),
		RawDepth: depth,
		DepthMM:  math.Round(float64(depth)*unitMM*1000) / 1000,
	}, true
}

// BuildReadPollRate builds CMD 0x21 sub 0x09 read request.
func BuildReadPollRate() []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[4] = 0x01
	p[5] = 0x09
	return p
}

// BuildSetPollRate builds CMD 0x21 sub 0x09 write request (1, 2, 4, or 8 kHz).
func BuildSetPollRate(rate uint8) []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[5] = 0x09
	p[6] = 0x01
	p[7] = rate
	return p
}

// BuildGetProfileIndex builds CMD 0x21 sub 0x11.
func BuildGetProfileIndex() []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[5] = 0x11
	return p
}

// BuildSetProfileIndex builds CMD 0x21 sub 0x12.
func BuildSetProfileIndex(idx uint8) []byte {
	p := newPayload()
	p[0] = CmdTrigger
	p[5] = 0x12
	p[6] = idx
	return p
}

// BuildReadDeadband builds CMD 0x26 sub 0x00.
func BuildReadDeadband() []byte {
	p := newPayload()
	p[0] = CmdDeadband
	p[1] = 0x00
	return p
}

// BuildSetDeadbandPackets builds the 5 paginated CMD 0x26 sub 0x01 packets (agreement.js:881-899).
func BuildSetDeadbandPackets(entries map[int]Deadband) [][]byte {
	raw := make([]byte, MaxKeys*2) // 264 bytes
	for idx, db := range entries {
		if idx >= 0 && idx < MaxKeys {
			raw[2*idx] = db.Top
			raw[2*idx+1] = db.Bottom
		}
	}
	const chunk = 0x3A // 58 bytes
	numPages := (len(raw) + chunk - 1) / chunk
	packets := make([][]byte, 0, numPages)
	for page := 0; page < numPages; page++ {
		start := page * chunk
		end := start + chunk
		if end > len(raw) {
			end = len(raw)
		}
		p := newPayload()
		p[0] = CmdDeadband
		p[1] = 0x01
		p[2] = uint8((page >> 8) & 0xFF)
		p[3] = uint8(page & 0xFF)
		p[4] = uint8(end - start)
		copy(p[5:], raw[start:end])
		packets = append(packets, p)
	}
	return packets
}

// BuildSetPerformance builds CMD 0x14 WinLock + 6KRO write packet (agreement.js:614-621).
func BuildSetPerformance(wl WinLock, is6Key bool) []byte {
	p := newPayload()
	p[0] = CmdSystem
	p[4] = 0x01
	b := wl.Byte()
	p[12] = b & 1
	p[13] = (b >> 1) & 1
	p[14] = (b >> 2) & 1
	p[15] = (b >> 3) & 1
	if is6Key {
		p[18] = 1
	}
	return p
}

// BuildGetSwitchList builds CMD 0x25 sub 0x00.
func BuildGetSwitchList() []byte {
	p := newPayload()
	p[0] = CmdSwitch
	p[1] = 0x00
	return p
}

// BuildGetKeySwitches builds CMD 0x25 sub 0x02.
func BuildGetKeySwitches() []byte {
	p := newPayload()
	p[0] = CmdSwitch
	p[1] = 0x02
	return p
}
