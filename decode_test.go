package main

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
)

func TestDecodeFileTestdata(t *testing.T) {
	tests := map[string]string{
		"hello.png": "hello qrtools",
		"url.jpg":   "https://example.com/qrtools",
		// QR toàn chữ số: chống hồi quy cho lỗi đảo thứ tự chữ số
		"phone.png": "0912345678",
	}
	for file, want := range tests {
		t.Run(file, func(t *testing.T) {
			got, err := decodeFile(filepath.Join("testdata", file))
			if err != nil {
				t.Fatalf("decodeFile: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("đọc được %d mã QR, mong đợi 1", len(got))
			}
			if got[0] != want {
				t.Errorf("nội dung = %q, mong đợi %q", got[0], want)
			}
		})
	}
}

func TestDecodeFileMissing(t *testing.T) {
	_, err := decodeFile(filepath.Join(t.TempDir(), "khong-ton-tai.png"))
	if err == nil {
		t.Fatal("mong đợi lỗi khi file không tồn tại")
	}
}

func TestDecodeFileNotAnImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.png")
	if err := os.WriteFile(path, []byte("đây không phải ảnh"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := decodeFile(path); err == nil {
		t.Fatal("mong đợi lỗi khi file không phải ảnh hợp lệ")
	}
}

func TestDecodeImageMultipleQR(t *testing.T) {
	const (
		left  = "trai: 0912345678"
		right = "phai: https://example.com"
		size  = 256
		pad   = 32
	)

	leftImg, err := buildQRImage(left, defaultOptions("a.png"))
	if err != nil {
		t.Fatalf("buildQRImage: %v", err)
	}
	rightImg, err := buildQRImage(right, defaultOptions("b.png"))
	if err != nil {
		t.Fatalf("buildQRImage: %v", err)
	}

	// ghép hai mã QR lên cùng một nền trắng, cách nhau một khoảng trắng
	canvas := image.NewRGBA(image.Rect(0, 0, size*2+pad*3, size+pad*2))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(pad, pad, pad+size, pad+size), leftImg, leftImg.Bounds().Min, draw.Src)
	draw.Draw(canvas, image.Rect(pad*2+size, pad, pad*2+size*2, pad+size), rightImg, rightImg.Bounds().Min, draw.Src)

	got, err := decodeImage(canvas)
	if err != nil {
		t.Fatalf("decodeImage: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("đọc được %d mã QR, mong đợi 2: %v", len(got), got)
	}

	found := map[string]bool{got[0]: true, got[1]: true}
	for _, want := range []string{left, right} {
		if !found[want] {
			t.Errorf("thiếu nội dung %q trong kết quả %v", want, got)
		}
	}
}

func TestDecodeImageWithoutQR(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.Set(x, y, color.White)
		}
	}

	_, err := decodeImage(img)
	if err == nil {
		t.Fatal("mong đợi lỗi khi ảnh không chứa mã QR")
	}
	if !errors.Is(err, errNoQRFound) {
		t.Errorf("lỗi = %v, mong đợi bọc errNoQRFound", err)
	}
}
