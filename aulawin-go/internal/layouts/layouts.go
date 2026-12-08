package layouts

import (
	"embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

//go:embed data/*.json
var dataFS embed.FS

type DeviceCatalog struct {
	Devices []DeviceSpec `json:"device"`
}

type DeviceSpec struct {
	VIDStr   string `json:"vid"`
	PIDStr   string `json:"pid"`
	Name     string `json:"name"`
	Product  string `json:"product"`
	Company  string `json:"company"`
	Title    string `json:"title"`
	LogoType string `json:"logoType"`
	HasLight bool   `json:"hasLight"`
	Width    string `json:"width"`
	Height   string `json:"height"`
}

func (d DeviceSpec) VID() uint16 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(d.VIDStr), "0x"), 16, 16)
	return uint16(v)
}

func (d DeviceSpec) PID() uint16 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(d.PIDStr), "0x"), 16, 16)
	return uint16(v)
}

func (d DeviceSpec) WidthFloat() float64 {
	v, _ := strconv.ParseFloat(d.Width, 64)
	return v
}

func (d DeviceSpec) HeightFloat() float64 {
	v, _ := strconv.ParseFloat(d.Height, 64)
	return v
}

type rawKeyLayout struct {
	Type string      `json:"type"`
	Keys []rawKeyDef `json:"keys"`
}

type rawKeyDef struct {
	Index   string `json:"index"`
	Name    string `json:"name"`
	Code    string `json:"code"`
	HIDCode string `json:"hidCode"`
	Width   string `json:"width"`
	Height  string `json:"height"`
	X       string `json:"x"`
	Y       string `json:"y"`
	Center  bool   `json:"center,omitempty"`
}

type KeyLayout struct {
	Product string   `json:"product"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Width   float64  `json:"width"`
	Height  float64  `json:"height"`
	Keys    []KeyDef `json:"keys"`
}

type KeyDef struct {
	Index   int     `json:"index"`
	Row     int     `json:"row"`
	Col     int     `json:"col"`
	Name    string  `json:"name"`
	Code    string  `json:"code"`
	HIDCode uint8   `json:"hidCode"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Center  bool    `json:"center,omitempty"`
}

func LoadCatalog() ([]DeviceSpec, error) {
	b, err := dataFS.ReadFile("data/device.json")
	if err != nil {
		return nil, err
	}
	var cat DeviceCatalog
	if err := json.Unmarshal(b, &cat); err != nil {
		return nil, err
	}
	return cat.Devices, nil
}

func FindDeviceSpec(product string) (DeviceSpec, bool) {
	specs, err := LoadCatalog()
	if err != nil {
		return DeviceSpec{}, false
	}
	for _, s := range specs {
		if strings.EqualFold(s.Product, product) {
			return s, true
		}
	}
	return DeviceSpec{}, false
}

func LoadKeyLayout(product string) (*KeyLayout, error) {
	b, err := dataFS.ReadFile("data/" + product + ".json")
	if err != nil {
		// Fallback to WIN 60 HE layout if unknown product
		return nil, fmt.Errorf("layout for product %q not embedded: %w", product, err)
	}
	var raw rawKeyLayout
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	spec, _ := FindDeviceSpec(product)
	layoutType := raw.Type
	if layoutType == "" {
		layoutType = "us"
	}
	kl := &KeyLayout{
		Product: product,
		Name:    spec.Name,
		Type:    layoutType,
		Width:   spec.WidthFloat(),
		Height:  spec.HeightFloat(),
		Keys:    make([]KeyDef, 0, len(raw.Keys)),
	}
	if kl.Width == 0 {
		kl.Width = 625.5
	}
	if kl.Height == 0 {
		kl.Height = 217
	}
	for _, rk := range raw.Keys {
		idx, _ := strconv.Atoi(rk.Index)
		hidCode, _ := strconv.ParseUint(rk.HIDCode, 16, 8)
		w, _ := strconv.ParseFloat(rk.Width, 64)
		h, _ := strconv.ParseFloat(rk.Height, 64)
		x, _ := strconv.ParseFloat(rk.X, 64)
		y, _ := strconv.ParseFloat(rk.Y, 64)
		kl.Keys = append(kl.Keys, KeyDef{
			Index:   idx,
			Row:     idx / 22,
			Col:     idx % 22,
			Name:    rk.Name,
			Code:    rk.Code,
			HIDCode: uint8(hidCode),
			Width:   w,
			Height:  h,
			X:       x,
			Y:       y,
			Center:  rk.Center,
		})
	}
	return kl, nil
}
