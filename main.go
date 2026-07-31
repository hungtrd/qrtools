package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "qrtools",
	Short: "Công cụ tạo và đọc mã QR",
	Long: `qrtools là công cụ dòng lệnh làm việc với mã QR:

  encode  tạo ảnh QR (PNG/JPG) từ một chuỗi
  decode  đọc nội dung mã QR từ đường dẫn ảnh
  totp    trích secret TOTP từ QR của Google Authenticator`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	rootCmd.AddCommand(encodeCmd, decodeCmd, totpCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "lỗi:", err)
		os.Exit(1)
	}
}
