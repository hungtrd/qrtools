package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/spf13/cobra"
)

// encodeOptions gom toàn bộ tuỳ chọn của lệnh encode.
type encodeOptions struct {
	Output   string
	Size     int
	Level    string
	FG       string
	BG       string
	Quality  int
	NoBorder bool
}

var encodeOpts encodeOptions

var encodeCmd = &cobra.Command{
	Use:   "encode <text>",
	Short: "Tạo ảnh QR (PNG/JPG) từ một chuỗi",
	Long: `Tạo ảnh QR từ một chuỗi và ghi ra file.

Định dạng ảnh được suy ra từ đuôi của --output: .png, .jpg hoặc .jpeg.`,
	Example: `  qrtools encode -o qr.png "https://example.com"
  qrtools encode -o qr.jpg -s 512 -l H --fg '#1a1a1a' --bg '#ffffff' "Xin chào"`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runEncode(args[0], encodeOpts)
	},
}

func init() {
	f := encodeCmd.Flags()
	f.StringVarP(&encodeOpts.Output, "output", "o", "qr.png", "đường dẫn file ảnh xuất ra (.png/.jpg/.jpeg)")
	f.IntVarP(&encodeOpts.Size, "size", "s", 256, "cạnh của ảnh, tính bằng pixel")
	f.StringVarP(&encodeOpts.Level, "level", "l", "M", "mức sửa lỗi: L, M, Q hoặc H")
	f.StringVar(&encodeOpts.FG, "fg", "#000000", "màu của mã QR, dạng hex")
	f.StringVar(&encodeOpts.BG, "bg", "#ffffff", "màu nền, dạng hex")
	f.IntVar(&encodeOpts.Quality, "quality", 90, "chất lượng JPEG từ 1 đến 100 (bỏ qua với PNG)")
	f.BoolVar(&encodeOpts.NoBorder, "no-border", false, "bỏ viền trắng (quiet zone) quanh mã QR")
}

func runEncode(text string, opt encodeOptions) error {
	img, err := buildQRImage(text, opt)
	if err != nil {
		return err
	}
	if err := writeImageFile(img, opt.Output, opt.Quality); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "đã tạo %s (%dx%d px, mức sửa lỗi %s)\n",
		opt.Output, opt.Size, opt.Size, strings.ToUpper(opt.Level))
	return nil
}

// buildQRImage dựng ảnh QR trong bộ nhớ từ text và các tuỳ chọn.
func buildQRImage(text string, opt encodeOptions) (image.Image, error) {
	if text == "" {
		return nil, fmt.Errorf("nội dung cần mã hoá không được rỗng")
	}
	if opt.Size <= 0 {
		return nil, fmt.Errorf("--size phải lớn hơn 0, đang nhận %d", opt.Size)
	}

	level, err := parseRecoveryLevel(opt.Level)
	if err != nil {
		return nil, err
	}
	fg, err := parseHexColor(opt.FG)
	if err != nil {
		return nil, fmt.Errorf("--fg không hợp lệ: %w", err)
	}
	bg, err := parseHexColor(opt.BG)
	if err != nil {
		return nil, fmt.Errorf("--bg không hợp lệ: %w", err)
	}

	qr, err := qrcode.New(text, level)
	if err != nil {
		return nil, fmt.Errorf("không tạo được mã QR: %w", err)
	}
	qr.ForegroundColor = fg
	qr.BackgroundColor = bg
	qr.DisableBorder = opt.NoBorder

	return qr.Image(opt.Size), nil
}

// writeImageFile ghi ảnh ra đĩa theo định dạng suy ra từ đuôi file. File được
// ghi vào một file tạm cùng thư mục rồi mới đổi tên, để lỗi giữa chừng không
// để lại file hỏng ở đường dẫn đích.
func writeImageFile(img image.Image, path string, quality int) error {
	if path == "" {
		return fmt.Errorf("--output không được rỗng")
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return fmt.Errorf("định dạng %q không được hỗ trợ, chỉ nhận .png, .jpg hoặc .jpeg", ext)
	}
	if ext != ".png" && (quality < 1 || quality > 100) {
		return fmt.Errorf("--quality phải nằm trong khoảng 1..100, đang nhận %d", quality)
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".qrtools-*")
	if err != nil {
		return fmt.Errorf("không tạo được file tạm trong %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName) // no-op nếu rename đã thành công
	}()

	if ext == ".png" {
		err = png.Encode(tmp, img)
	} else {
		err = jpeg.Encode(tmp, flattenOnWhite(img), &jpeg.Options{Quality: quality})
	}
	if err != nil {
		return fmt.Errorf("không ghi được ảnh: %w", err)
	}
	// CreateTemp tạo file với quyền 0600, đưa về quyền thông thường của file ảnh.
	if err := tmp.Chmod(0o644); err != nil {
		return fmt.Errorf("không đặt được quyền cho file tạm: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("không đóng được file tạm: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("không ghi được %s: %w", path, err)
	}
	return nil
}

// flattenOnWhite ghép ảnh lên nền trắng vì JPEG không hỗ trợ kênh alpha.
func flattenOnWhite(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(b)
	draw.Draw(out, b, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, b, img, b.Min, draw.Over)
	return out
}

// parseRecoveryLevel đổi ký hiệu chuẩn L/M/Q/H sang hằng số của skip2. Lưu ý
// tên trong thư viện lệch một bậc so với ký hiệu chuẩn: Q là High, H là Highest.
func parseRecoveryLevel(s string) (qrcode.RecoveryLevel, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "L":
		return qrcode.Low, nil
	case "M":
		return qrcode.Medium, nil
	case "Q":
		return qrcode.High, nil
	case "H":
		return qrcode.Highest, nil
	default:
		return 0, fmt.Errorf("mức sửa lỗi %q không hợp lệ, chỉ nhận L, M, Q hoặc H", s)
	}
}

// parseHexColor nhận các dạng #RGB, #RRGGBB, #RRGGBBAA (dấu # là tuỳ chọn).
func parseHexColor(s string) (color.Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if h == "" {
		return nil, fmt.Errorf("màu rỗng")
	}

	var parts []string
	switch len(h) {
	case 3:
		parts = []string{h[0:1] + h[0:1], h[1:2] + h[1:2], h[2:3] + h[2:3], "ff"}
	case 6:
		parts = []string{h[0:2], h[2:4], h[4:6], "ff"}
	case 8:
		parts = []string{h[0:2], h[2:4], h[4:6], h[6:8]}
	default:
		return nil, fmt.Errorf("màu %q phải có 3, 6 hoặc 8 ký tự hex", s)
	}

	rgba := make([]uint8, 4)
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 16, 8)
		if err != nil {
			return nil, fmt.Errorf("màu %q chứa ký tự hex không hợp lệ", s)
		}
		rgba[i] = uint8(v)
	}
	return color.RGBA{R: rgba[0], G: rgba[1], B: rgba[2], A: rgba[3]}, nil
}
