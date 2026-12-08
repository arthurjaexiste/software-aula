package protocol

const (
	ReportID    = 0x01
	PayloadSize = 63 // 0x3F bytes (+1 byte ReportID = 64 bytes on wire)

	UsagePage = 0xFF1B
	Usage     = 0x0091

	MatrixRows = 6
	MatrixCols = 22 // 0x16
	MaxKeys    = MatrixRows * MatrixCols // 132 (0x84)

	CmdInfo           = 0x01
	CmdSideLightList  = 0x02
	CmdLight          = 0x07
	CmdSideLight      = 0x08
	CmdCustomLight    = 0x09
	CmdLightList      = 0x0A
	CmdIdentify       = 0x0D
	CmdFnLockMask     = 0x0E
	CmdSystem         = 0x14
	CmdMusicRhythm    = 0x17
	CmdKeymap         = 0x18
	CmdMacro          = 0x19
	CmdTrigger        = 0x21
	CmdAdvancedKeys   = 0x22
	CmdSOCD           = 0x24
	CmdSwitch         = 0x25
	CmdDeadband       = 0x26

	TriggerModeNormal     = 0x00
	TriggerModeRTUnified  = 0x0C
	TriggerModeRTSeparate = 0x0D
)

// KnownVIDPID represents supported white-label AULA/Suoai/iLLumiPC USB IDs.
type VIDPID struct {
	VID uint16
	PID uint16
}

var KnownDevices = []VIDPID{
	{0x2E3C, 0xC365}, // AULA WIN 60 HE / WIN 68 HE / KP-TE153
	{0x2E3C, 0xC366}, // GamePad Xbox360 mode
	{0x2E3C, 0xC367}, // GamePad Classical mode
	{0x2E3C, 0xC368},
	{0x2E3C, 0xC369},
	{0x2E3C, 0xC370}, // Wireless / battery
	{0x2E3C, 0xC371}, // Wireless / battery
	{0x2E3C, 0x7500},
	{0x2E3C, 0x7501},
	{0x2E3C, 0x7502},
	{0x2E3C, 0x7503},
	{0x2E3C, 0x7505},
	{0x0416, 0x7472},
	{0x0416, 0x7402},
	{0x0416, 0x7372},
	{0x0416, 0xC345},
	{0x0416, 0xC375},
	{0x0416, 0x7000},
	{0x0416, 0x7474},
	{0x0416, 0x7500},
	{0x17EF, 0x61D4},
	{0x17EF, 0x61D6},
	{0x117F, 0x4006},
	{0x34D3, 0x5301},
	{0x24AE, 0x187B},
}

type RGB struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

type Identity struct {
	Raw      string `json:"raw"`
	Product  string `json:"product"`
	Version  string `json:"version"`
	IsDongle bool   `json:"isDongle"`
}

type Capabilities struct {
	SOCD              bool `json:"socd"`
	AnyKeyCalibration bool `json:"anyKeyCalibration"`
	CustomLight       bool `json:"customLight"`
	MoreSwitch        bool `json:"moreSwitch"`
	PollRate          bool `json:"pollRate"`
	Deadband          bool `json:"deadband"`
	MusicRhythm       bool `json:"musicRhythm"`
	NKROSwitch        bool `json:"nkroSwitch"`
	HighPrecision     bool `json:"highPrecision"`
	GamePad           bool `json:"gamePad"`
	RapidStop         bool `json:"rapidStop"`
	ReleaseKeyRT      bool `json:"releaseKeyRT"`
}

type WinLock struct {
	DisableWin      bool `json:"disableWin"`
	DisableShiftTab bool `json:"disableShiftTab"`
	DisableAltF4    bool `json:"disableAltF4"`
	DisableAltTab   bool `json:"disableAltTab"`
}

func (w WinLock) Byte() uint8 {
	var b uint8
	if w.DisableWin {
		b |= 1 << 0
	}
	if w.DisableShiftTab {
		b |= 1 << 1
	}
	if w.DisableAltF4 {
		b |= 1 << 2
	}
	if w.DisableAltTab {
		b |= 1 << 3
	}
	return b
}

func ParseWinLock(b uint8) WinLock {
	return WinLock{
		DisableWin:      b&(1<<0) != 0,
		DisableShiftTab: b&(1<<1) != 0,
		DisableAltF4:    b&(1<<2) != 0,
		DisableAltTab:   b&(1<<3) != 0,
	}
}

type DeviceInfoState struct {
	ModeByte      uint8        `json:"modeByte"`
	TriMode       uint8        `json:"triMode"`
	TriModeName   string       `json:"triModeName"`
	Charging      bool         `json:"charging"`
	Battery       uint8        `json:"battery"`
	Capabilities  Capabilities `json:"capabilities"`
	WinLock       WinLock      `json:"winLock"`
	MusicRhythmOn bool         `json:"musicRhythmOn"`
	Is6KeyMode    bool         `json:"is6KeyMode"`
}

type LightCaps struct {
	Modes         []int `json:"modes"`
	MaxBrightness uint8 `json:"maxBrightness"`
	MaxSpeed      uint8 `json:"maxSpeed"`
}

type LightConfig struct {
	Mode       uint8 `json:"mode"`
	Brightness uint8 `json:"brightness"`
	Speed      uint8 `json:"speed"`
	Foreground RGB   `json:"foreground"`
	Background RGB   `json:"background"`
	Direction  uint8 `json:"direction"`
	FullColor  bool  `json:"fullColor"`
	PowerOn    bool  `json:"powerOn"` // Wire encoding is inverted: 0=ON, 1=OFF
}

type TriggerSpec struct {
	MaxTravel uint16  `json:"maxTravel"` // in raw units
	MinTravel uint16  `json:"minTravel"` // in raw units
	UnitMM    float64 `json:"unitMM"`    // mm per raw unit (e.g., 0.01, 0.02, 0.04, 0.1)
	MaxMM     float64 `json:"maxMM"`
	MinMM     float64 `json:"minMM"`
}

type KeyTrigger struct {
	Index     int    `json:"index"`
	Mode      uint8  `json:"mode"`      // 0x00=Normal, 0x0C=RT Unified, 0x0D=RT Separate
	Travel    uint16 `json:"travel"`    // raw units
	Interval1 uint16 `json:"interval1"` // RT press sensitivity (raw units)
	Interval2 uint16 `json:"interval2"` // RT release sensitivity (raw units)
}

type Deadband struct {
	Top    uint8 `json:"top"`    // raw units
	Bottom uint8 `json:"bottom"` // raw units
}

type TravelSample struct {
	Row       uint8   `json:"row"`
	Col       uint8   `json:"col"`
	KeyIndex  int     `json:"keyIndex"`
	RawDepth  uint16  `json:"rawDepth"`
	DepthMM   float64 `json:"depthMM"`
	Timestamp int64   `json:"timestamp"`
}

type SwitchInfo struct {
	ID       uint8   `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	TravelMM float64 `json:"travelMM"`
	ColorHex string  `json:"colorHex"`
}

var LightModeNames = map[uint8]string{
	0:   "Estático (Static)",
	1:   "Respiração (Breath)",
	2:   "Onda (Wave)",
	3:   "Neon",
	4:   "Radar",
	6:   "Reativo (Reactive)",
	7:   "Aurora",
	8:   "Ondulação (Ripple)",
	9:   "Estrelas (Twinkle)",
	10:  "Personalizado por Tecla (Custom)",
	11:  "Cruz (Cross)",
	12:  "Resposta por Velocidade",
	14:  "Ondulação Automática",
	15:  "Corrida (Striation)",
	16:  "Fogos de Artifício (Fireworks)",
	100: "Ritmo Musical",
}

var SideLightModeNames = map[uint8]string{
	0: "Estático (Static)",
	1: "Respiração (Breath)",
	2: "Onda (Wave)",
	3: "Colisão (Collision)",
	4: "Neon",
	5: "Desligado (Close)",
}

var DirectionNames = map[uint8]string{
	0: "Direita / Horário",
	1: "Esquerda / Anti-horário",
	2: "Cima",
	3: "Baixo",
	4: "Expandir (Spread)",
	5: "Concentrar (Gather)",
}

var SwitchCatalog = map[uint8]SwitchInfo{
	1:  {1, "HM1", "Greywood Magnetic (灰木磁轴)", 3.4, "#0080ff"},
	2:  {2, "HH1", "Black Emperor Magnetic (黑皇磁轴)", 3.4, "#808032"},
	3:  {3, "CY1", "Jade Magnetic (磁玉轴)", 3.4, "#808080"},
	4:  {4, "TW1", "Uranus Magnetic (天王磁轴)", 3.4, "#396270"},
	5:  {5, "TC1", "TTC Kom (万磁王轴)", 3.4, "#c800c8"},
	6:  {6, "SL1", "Vector Magnetic (矢量磁轴)", 3.4, "#e6630b"},
	7:  {7, "FZ1", "Pink Magnetic (粉轴)", 3.9, "#dc9090"},
	8:  {8, "GJP", "Gateron Jade Pro", 3.4, "#64a08c"},
	9:  {9, "HMZ", "Haimu Magnetic (海木轴)", 3.4, "#90c583"},
	10: {10, "GW1", "Gateron K2-20 White", 3.9, "#a4a89a"},
	11: {11, "VA1", "VARO Very Peri", 3.4, "#8b9d8d"},
	12: {12, "OTK", "OTK Magnetic", 3.4, "#399db5"},
	13: {13, "CN1", "Cineng Magnetic (磁能磁轴)", 3.4, "#cb9189"},
	14: {14, "RY1", "Ruyi Magnetic (如意轴)", 3.4, "#c28f64"},
	15: {15, "WCG", "Wanci Gaming (万磁Gaming轴)", 3.4, "#b2b2b2"},
	16: {16, "JY1", "Silent Magnetic (静音磁轴)", 3.6, "#717171"},
	17: {17, "CS1", "Cishen Magnetic (磁神轴)", 3.4, "#579892"},
	18: {18, "VA2", "Contactless Very Peri", 3.4, "#757ec0"},
	19: {19, "CD", "CD Magnetic", 3.4, "#bac5cb"},
	21: {21, "YH1", "Jade King Switch", 3.4, "#ffcc00"},
	22: {22, "EM1", "Electro Magnetic Switch", 3.5, "#d28b42"},
	23: {23, "GGS", "Gateron Genty Silent", 3.5, "#6e63ab"},
}
