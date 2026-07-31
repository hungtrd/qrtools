package main

import (
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// otpParams là thông tin của một tài khoản OTP, dùng chung cho cả payload
// migration của Google Authenticator lẫn URI otpauth:// đơn lẻ.
type otpParams struct {
	Secret    []byte
	Name      string
	Issuer    string
	Algorithm string // SHA1, SHA256, SHA512
	Digits    int
	Type      string // totp hoặc hotp
	Counter   uint64 // chỉ có nghĩa với hotp
	Period    int    // chỉ có nghĩa với totp
}

// SecretBase32 trả về secret ở dạng base32 không padding — dạng mà các app
// xác thực nhận vào. Secret trong protobuf là bytes thô, không phải base32.
func (p otpParams) SecretBase32() string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(p.Secret)
}

// URI dựng lại URI otpauth:// tiêu chuẩn để nhập vào app khác hoặc mã hoá lại
// thành QR.
func (p otpParams) URI() string {
	label := p.Name
	if p.Issuer != "" {
		label = p.Issuer + ":" + p.Name
	}

	q := url.Values{}
	q.Set("secret", p.SecretBase32())
	if p.Issuer != "" {
		q.Set("issuer", p.Issuer)
	}
	q.Set("algorithm", p.Algorithm)
	q.Set("digits", strconv.Itoa(p.Digits))
	if p.Type == "hotp" {
		q.Set("counter", strconv.FormatUint(p.Counter, 10))
	} else {
		q.Set("period", strconv.Itoa(p.Period))
	}

	u := url.URL{
		Scheme: "otpauth",
		Host:   p.Type,
		Path:   "/" + label,
		// Encode() mã hoá dấu cách thành '+'; đúng chuẩn query nhưng một số app
		// TOTP đọc thô và hiện ra 'Example+Corp'. Key URI Format dùng %20 nên đổi
		// lại cho an toàn — giá trị có dấu '+' thật đã thành %2B từ trước.
		RawQuery: strings.ReplaceAll(q.Encode(), "+", "%20"),
	}
	return u.String()
}

var totpOpts struct {
	QRDir string
	Size  int
}

var totpCmd = &cobra.Command{
	Use:   "totp <ảnh-hoặc-URI>",
	Short: "Trích secret TOTP từ QR của Google Authenticator",
	Long: `Đọc thông tin tài khoản OTP và in ra secret dạng base32 cùng URI otpauth://.

Tham số có thể là đường dẫn ảnh QR, hoặc chuỗi URI dán trực tiếp. Hỗ trợ cả
otpauth-migration:// (bản export nhiều tài khoản của Google Authenticator) lẫn
otpauth:// (một tài khoản).`,
	Example: `  qrtools totp export.png
  qrtools totp 'otpauth-migration://offline?data=CjMKFDPz...'
  qrtools totp export.png --qr-dir ./accounts`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		accounts, err := loadOTPAccounts(args[0])
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		for i, a := range accounts {
			if i > 0 {
				fmt.Fprintln(out)
			}
			title := a.Name
			if a.Issuer != "" {
				title = a.Issuer + ": " + a.Name
			}
			fmt.Fprintf(out, "[%d] %s\n", i+1, title)
			fmt.Fprintf(out, "    secret     %s\n", a.SecretBase32())
			if a.Type == "hotp" {
				fmt.Fprintf(out, "    thông số   %s, %d chữ số, counter %d\n", a.Algorithm, a.Digits, a.Counter)
			} else {
				fmt.Fprintf(out, "    thông số   %s, %d chữ số, chu kỳ %ds\n", a.Algorithm, a.Digits, a.Period)
			}
			fmt.Fprintf(out, "    uri        %s\n", a.URI())
		}

		if totpOpts.QRDir != "" {
			files, err := writeAccountQRs(accounts, totpOpts.QRDir, totpOpts.Size)
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr)
			for _, f := range files {
				fmt.Fprintf(os.Stderr, "đã tạo %s\n", f)
			}
		}

		fmt.Fprintln(os.Stderr, "\ncảnh báo: secret ở trên đủ để sinh mã OTP, đừng để lọt vào log hay lịch sử shell")
		return nil
	},
}

func init() {
	f := totpCmd.Flags()
	f.StringVar(&totpOpts.QRDir, "qr-dir", "", "xuất mỗi tài khoản thành một file QR otpauth:// trong thư mục này")
	f.IntVarP(&totpOpts.Size, "size", "s", 256, "kích thước các QR xuất ra bởi --qr-dir, tính bằng pixel")
}

// loadOTPAccounts nhận đường dẫn ảnh hoặc chuỗi URI và trả về danh sách tài khoản.
func loadOTPAccounts(input string) ([]otpParams, error) {
	if strings.HasPrefix(input, "otpauth-migration://") || strings.HasPrefix(input, "otpauth://") {
		return parseOTPURI(input)
	}

	payloads, err := decodeFile(input)
	if err != nil {
		return nil, err
	}

	var accounts []otpParams
	for _, p := range payloads {
		got, err := parseOTPURI(p)
		if err != nil {
			return nil, fmt.Errorf("mã QR trong %s không phải QR xác thực hai lớp: %w", input, err)
		}
		accounts = append(accounts, got...)
	}
	return accounts, nil
}

// parseOTPURI phân tích một chuỗi otpauth-migration:// hoặc otpauth://.
func parseOTPURI(raw string) ([]otpParams, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("không phân tích được URI: %w", err)
	}

	switch u.Scheme {
	case "otpauth-migration":
		data := u.Query().Get("data")
		if data == "" {
			return nil, fmt.Errorf("URI migration thiếu tham số data")
		}
		payload, err := decodeBase64Flexible(data)
		if err != nil {
			return nil, fmt.Errorf("tham số data không phải base64 hợp lệ: %w", err)
		}
		return parseMigrationPayload(payload)
	case "otpauth":
		p, err := parseSingleOTPAuth(u)
		if err != nil {
			return nil, err
		}
		return []otpParams{p}, nil
	default:
		return nil, fmt.Errorf("scheme %q không được hỗ trợ, cần otpauth:// hoặc otpauth-migration://", u.Scheme)
	}
}

// parseSingleOTPAuth đọc URI otpauth:// của một tài khoản.
func parseSingleOTPAuth(u *url.URL) (otpParams, error) {
	q := u.Query()
	secret := strings.ToUpper(strings.TrimSpace(q.Get("secret")))
	if secret == "" {
		return otpParams{}, fmt.Errorf("URI otpauth thiếu tham số secret")
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(secret, "="))
	if err != nil {
		return otpParams{}, fmt.Errorf("secret không phải base32 hợp lệ: %w", err)
	}

	p := otpParams{
		Secret:    key,
		Algorithm: "SHA1",
		Digits:    6,
		Period:    30,
		Type:      "totp",
	}
	if t := strings.ToLower(u.Host); t == "hotp" {
		p.Type = "hotp"
	}

	label := strings.TrimPrefix(u.Path, "/")
	if issuer, name, ok := strings.Cut(label, ":"); ok {
		p.Issuer, p.Name = strings.TrimSpace(issuer), strings.TrimSpace(name)
	} else {
		p.Name = label
	}
	if v := q.Get("issuer"); v != "" {
		p.Issuer = v
	}
	if v := q.Get("algorithm"); v != "" {
		p.Algorithm = strings.ToUpper(v)
	}
	if v, err := strconv.Atoi(q.Get("digits")); err == nil && v > 0 {
		p.Digits = v
	}
	if v, err := strconv.Atoi(q.Get("period")); err == nil && v > 0 {
		p.Period = v
	}
	if v, err := strconv.ParseUint(q.Get("counter"), 10, 64); err == nil {
		p.Counter = v
	}
	return p, nil
}

// Bảng ánh xạ enum của protobuf MigrationPayload trong Google Authenticator.
var (
	migrationAlgorithms = map[uint64]string{1: "SHA1", 2: "SHA256", 3: "SHA512", 4: "MD5"}
	migrationDigits     = map[uint64]int{1: 6, 2: 8}
	migrationTypes      = map[uint64]string{1: "hotp", 2: "totp"}
)

// parseMigrationPayload đọc protobuf MigrationPayload. Schema nhỏ và cố định nên
// đọc trực tiếp bằng bộ phân tích wire format ở dưới, không cần sinh code protobuf:
//
//	message OtpParameters { bytes secret=1; string name=2; string issuer=3;
//	                        Algorithm algorithm=4; DigitCount digits=5;
//	                        OtpType type=6; int64 counter=7; }
//	message MigrationPayload { repeated OtpParameters otp_parameters=1; ... }
func parseMigrationPayload(raw []byte) ([]otpParams, error) {
	var accounts []otpParams

	err := walkProtobuf(raw, func(field int, wire int, num uint64, data []byte) error {
		if field != 1 || wire != 2 {
			return nil // version / batch_size / batch_index — không cần dùng
		}

		p := otpParams{Algorithm: "SHA1", Digits: 6, Type: "totp", Period: 30}
		err := walkProtobuf(data, func(field int, wire int, num uint64, data []byte) error {
			switch field {
			case 1:
				p.Secret = data
			case 2:
				p.Name = string(data)
			case 3:
				p.Issuer = string(data)
			case 4:
				if v, ok := migrationAlgorithms[num]; ok {
					p.Algorithm = v
				}
			case 5:
				if v, ok := migrationDigits[num]; ok {
					p.Digits = v
				}
			case 6:
				if v, ok := migrationTypes[num]; ok {
					p.Type = v
				}
			case 7:
				p.Counter = num
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(p.Secret) == 0 {
			return fmt.Errorf("một tài khoản trong payload không có secret")
		}
		accounts = append(accounts, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, fmt.Errorf("payload migration không chứa tài khoản nào")
	}
	return accounts, nil
}

// walkProtobuf duyệt các trường của một message protobuf ở dạng wire format.
// Với wire type 0/1/5 giá trị nằm ở num, với wire type 2 nằm ở data.
func walkProtobuf(b []byte, fn func(field int, wire int, num uint64, data []byte) error) error {
	for i := 0; i < len(b); {
		key, n := binary.Uvarint(b[i:])
		if n <= 0 {
			return fmt.Errorf("protobuf hỏng: không đọc được tag tại byte %d", i)
		}
		i += n

		field, wire := int(key>>3), int(key&7)
		switch wire {
		case 0: // varint
			v, n := binary.Uvarint(b[i:])
			if n <= 0 {
				return fmt.Errorf("protobuf hỏng: varint lỗi ở trường %d", field)
			}
			i += n
			if err := fn(field, wire, v, nil); err != nil {
				return err
			}
		case 1, 5: // 64-bit hoặc 32-bit cố định
			width := 8
			if wire == 5 {
				width = 4
			}
			if len(b)-i < width {
				return fmt.Errorf("protobuf hỏng: thiếu dữ liệu ở trường %d", field)
			}
			var v uint64
			if wire == 5 {
				v = uint64(binary.LittleEndian.Uint32(b[i:]))
			} else {
				v = binary.LittleEndian.Uint64(b[i:])
			}
			i += width
			if err := fn(field, wire, v, nil); err != nil {
				return err
			}
		case 2: // chuỗi byte có độ dài
			l, n := binary.Uvarint(b[i:])
			if n <= 0 {
				return fmt.Errorf("protobuf hỏng: độ dài lỗi ở trường %d", field)
			}
			i += n
			if uint64(len(b)-i) < l {
				return fmt.Errorf("protobuf hỏng: trường %d dài %d byte nhưng chỉ còn %d", field, l, len(b)-i)
			}
			if err := fn(field, wire, 0, b[i:i+int(l)]); err != nil {
				return err
			}
			i += int(l)
		default:
			return fmt.Errorf("protobuf hỏng: wire type %d không được hỗ trợ ở trường %d", wire, field)
		}
	}
	return nil
}

// decodeBase64Flexible thử lần lượt các biến thể base64 vì bản export có thể
// dùng bảng mã chuẩn hoặc URL-safe, có hoặc không có padding.
func decodeBase64Flexible(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, enc := range encodings {
		b, err := enc.DecodeString(s)
		if err == nil {
			return b, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// writeAccountQRs xuất mỗi tài khoản thành một ảnh QR otpauth:// riêng.
func writeAccountQRs(accounts []otpParams, dir string, size int) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("không tạo được thư mục %s: %w", dir, err)
	}

	used := map[string]int{}
	files := make([]string, 0, len(accounts))
	for _, a := range accounts {
		base := sanitizeFilename(a.Issuer + "-" + a.Name)
		if n := used[base]; n > 0 {
			base = fmt.Sprintf("%s-%d", base, n+1)
		}
		used[base]++

		path := filepath.Join(dir, base+".png")
		opt := encodeOptions{Output: path, Size: size, Level: "M", FG: "#000000", BG: "#ffffff", Quality: 90}
		img, err := buildQRImage(a.URI(), opt)
		if err != nil {
			return nil, err
		}
		if err := writeImageFile(img, path, opt.Quality); err != nil {
			return nil, err
		}
		files = append(files, path)
	}
	return files, nil
}

// sanitizeFilename biến nhãn tài khoản thành tên file an toàn.
func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	if out == "" {
		out = "account"
	}
	return out
}
