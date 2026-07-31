package main

import (
	"errors"
	"fmt"
	"image"
	"os"

	// đăng ký decoder cho các định dạng ảnh thông dụng
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/makiuchi-d/gozxing"
	multiqr "github.com/makiuchi-d/gozxing/multi/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/spf13/cobra"
)

// errNoQRFound được trả về khi ảnh mở được nhưng không chứa mã QR nào.
var errNoQRFound = errors.New("không tìm thấy mã QR nào trong ảnh")

var decodeCmd = &cobra.Command{
	Use:   "decode <đường-dẫn-ảnh>",
	Short: "Đọc nội dung mã QR từ một file ảnh",
	Long: `Đọc mã QR từ file ảnh (PNG, JPG hoặc GIF) và in nội dung ra stdout.

Nếu ảnh chứa nhiều mã QR, mỗi nội dung được in trên một dòng.`,
	Example: `  qrtools decode qr.png
  qrtools decode ./images/ticket.jpg`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		payloads, err := decodeFile(args[0])
		if err != nil {
			return err
		}
		for _, p := range payloads {
			fmt.Fprintln(cmd.OutOrStdout(), p)
		}
		return nil
	},
}

// decodeFile mở ảnh tại path và trả về nội dung của mọi mã QR tìm được.
func decodeFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("không tìm thấy file %s", path)
		}
		return nil, fmt.Errorf("không mở được %s: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("không đọc được ảnh %s (chỉ hỗ trợ PNG, JPG, GIF): %w", path, err)
	}

	return decodeImage(img)
}

// decodeImage nhận diện mã QR trong một ảnh đã giải mã. Thử lần lượt bộ đọc
// nhiều mã trước, sau đó mới tới bộ đọc một mã — bộ đọc một mã đôi khi bắt được
// những ảnh mà bộ đọc nhiều mã bỏ sót.
func decodeImage(img image.Image) ([]string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("không xử lý được ảnh: %w", err)
	}

	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}

	if results, err := multiqr.NewQRCodeMultiReader().DecodeMultiple(bmp, hints); err == nil && len(results) > 0 {
		payloads := make([]string, 0, len(results))
		for _, r := range results {
			payloads = append(payloads, r.GetText())
		}
		return payloads, nil
	}

	result, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		var notFound gozxing.NotFoundException
		if errors.As(err, &notFound) {
			return nil, errNoQRFound
		}
		return nil, fmt.Errorf("%w: %v", errNoQRFound, err)
	}
	return []string{result.GetText()}, nil
}
