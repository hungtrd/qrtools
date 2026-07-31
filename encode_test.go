package main

import (
	"image/color"
	"path/filepath"
	"testing"

	qrcode "github.com/skip2/go-qrcode"
)

// defaultOptions khớp với giá trị mặc định của các flag trên encodeCmd.
func defaultOptions(output string) encodeOptions {
	return encodeOptions{
		Output:  output,
		Size:    256,
		Level:   "M",
		FG:      "#000000",
		BG:      "#ffffff",
		Quality: 90,
	}
}

func TestRoundTrip(t *testing.T) {
	texts := map[string]string{
		"ascii":      "hello qrtools",
		"vietnamese": "Xin chào Việt Nam — ăn cơm chưa?",
		"url":        "https://example.com/a/very/long/path?foo=bar&baz=qux#fragment",
		"numeric":    "0123456789012345678901234567890123456789",
	}
	exts := []string{".png", ".jpg", ".jpeg"}

	for name, text := range texts {
		for _, ext := range exts {
			t.Run(name+ext, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "qr"+ext)
				opt := defaultOptions(path)
				if err := runEncode(text, opt); err != nil {
					t.Fatalf("runEncode: %v", err)
				}

				got, err := decodeFile(path)
				if err != nil {
					t.Fatalf("decodeFile: %v", err)
				}
				if len(got) != 1 {
					t.Fatalf("đọc được %d mã QR, mong đợi 1", len(got))
				}
				if got[0] != text {
					t.Errorf("nội dung = %q, mong đợi %q", got[0], text)
				}
			})
		}
	}
}

func TestRoundTripWithOptions(t *testing.T) {
	const text = "tuỳ chọn màu và kích thước"
	path := filepath.Join(t.TempDir(), "qr.png")

	opt := defaultOptions(path)
	opt.Size = 512
	opt.Level = "H"
	opt.FG = "#1a1a1a"
	opt.BG = "#fffef5"
	if err := runEncode(text, opt); err != nil {
		t.Fatalf("runEncode: %v", err)
	}

	got, err := decodeFile(path)
	if err != nil {
		t.Fatalf("decodeFile: %v", err)
	}
	if len(got) != 1 || got[0] != text {
		t.Errorf("nội dung = %v, mong đợi [%q]", got, text)
	}
}

func TestBuildQRImageSize(t *testing.T) {
	img, err := buildQRImage("kiểm tra kích thước", defaultOptions("qr.png"))
	if err != nil {
		t.Fatalf("buildQRImage: %v", err)
	}
	if w := img.Bounds().Dx(); w != 256 {
		t.Errorf("chiều rộng = %d, mong đợi 256", w)
	}
	if h := img.Bounds().Dy(); h != 256 {
		t.Errorf("chiều cao = %d, mong đợi 256", h)
	}
}

func TestBuildQRImageInvalidInput(t *testing.T) {
	tests := map[string]func(*encodeOptions){
		"size bằng 0":    func(o *encodeOptions) { o.Size = 0 },
		"size âm":        func(o *encodeOptions) { o.Size = -10 },
		"level sai":      func(o *encodeOptions) { o.Level = "X" },
		"fg không hex":   func(o *encodeOptions) { o.FG = "#zzzzzz" },
		"bg thiếu ký tự": func(o *encodeOptions) { o.BG = "#ff" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			opt := defaultOptions("qr.png")
			mutate(&opt)
			if _, err := buildQRImage("nội dung", opt); err == nil {
				t.Error("mong đợi lỗi, nhưng không có")
			}
		})
	}

	t.Run("text rỗng", func(t *testing.T) {
		if _, err := buildQRImage("", defaultOptions("qr.png")); err == nil {
			t.Error("mong đợi lỗi khi text rỗng")
		}
	})
}

func TestWriteImageFileRejectsBadOutput(t *testing.T) {
	img, err := buildQRImage("nội dung", defaultOptions("qr.png"))
	if err != nil {
		t.Fatalf("buildQRImage: %v", err)
	}
	dir := t.TempDir()

	tests := map[string]struct {
		path    string
		quality int
	}{
		"đuôi không hỗ trợ": {filepath.Join(dir, "qr.bmp"), 90},
		"không có đuôi":     {filepath.Join(dir, "qr"), 90},
		"output rỗng":       {"", 90},
		"quality quá cao":   {filepath.Join(dir, "qr.jpg"), 101},
		"quality quá thấp":  {filepath.Join(dir, "qr.jpg"), 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if err := writeImageFile(img, tc.path, tc.quality); err == nil {
				t.Error("mong đợi lỗi, nhưng không có")
			}
		})
	}
}

func TestParseRecoveryLevel(t *testing.T) {
	valid := map[string]qrcode.RecoveryLevel{
		"L":   qrcode.Low,
		"M":   qrcode.Medium,
		"Q":   qrcode.High,
		"H":   qrcode.Highest,
		"l":   qrcode.Low,
		" h ": qrcode.Highest,
	}
	for in, want := range valid {
		got, err := parseRecoveryLevel(in)
		if err != nil {
			t.Errorf("parseRecoveryLevel(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("parseRecoveryLevel(%q) = %v, mong đợi %v", in, got, want)
		}
	}

	for _, in := range []string{"", "X", "MM", "1"} {
		if _, err := parseRecoveryLevel(in); err == nil {
			t.Errorf("parseRecoveryLevel(%q): mong đợi lỗi", in)
		}
	}
}

func TestParseHexColor(t *testing.T) {
	valid := map[string]color.RGBA{
		"#000000":   {0, 0, 0, 255},
		"ffffff":    {255, 255, 255, 255},
		"#f00":      {255, 0, 0, 255},
		"#1a2b3c":   {26, 43, 60, 255},
		"#1a2b3c80": {26, 43, 60, 128},
		" #FFF ":    {255, 255, 255, 255},
	}
	for in, want := range valid {
		got, err := parseHexColor(in)
		if err != nil {
			t.Errorf("parseHexColor(%q): %v", in, err)
			continue
		}
		if got != color.Color(want) {
			t.Errorf("parseHexColor(%q) = %v, mong đợi %v", in, got, want)
		}
	}

	for _, in := range []string{"", "#", "#ff", "#12345", "#zzzzzz", "red"} {
		if _, err := parseHexColor(in); err == nil {
			t.Errorf("parseHexColor(%q): mong đợi lỗi", in)
		}
	}
}
