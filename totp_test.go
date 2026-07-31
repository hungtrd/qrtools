package main

import (
	"encoding/base64"
	"encoding/binary"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

// Secret mẫu của RFC 6238 — dùng trong test để không phải nhúng secret thật.
const (
	testSecret       = "12345678901234567890"
	testSecretBase32 = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
)

// --- công cụ dựng protobuf cho test ---

func pbTag(field, wire int) []byte {
	return binary.AppendUvarint(nil, uint64(field)<<3|uint64(wire))
}

func pbVarint(field int, v uint64) []byte {
	return append(pbTag(field, 0), binary.AppendUvarint(nil, v)...)
}

func pbBytes(field int, b []byte) []byte {
	out := append(pbTag(field, 2), binary.AppendUvarint(nil, uint64(len(b)))...)
	return append(out, b...)
}

// buildMigrationURI dựng một URI otpauth-migration:// từ các tài khoản cho trước.
func buildMigrationURI(accounts ...[]byte) string {
	var payload []byte
	for _, a := range accounts {
		payload = append(payload, pbBytes(1, a)...)
	}
	payload = append(payload, pbVarint(2, 2)...) // version
	payload = append(payload, pbVarint(3, 1)...) // batch_size
	payload = append(payload, pbVarint(4, 0)...) // batch_index

	return "otpauth-migration://offline?data=" +
		url.QueryEscape(base64.StdEncoding.EncodeToString(payload))
}

func totpAccount(name, issuer string, algo, digits uint64) []byte {
	var a []byte
	a = append(a, pbBytes(1, []byte(testSecret))...)
	a = append(a, pbBytes(2, []byte(name))...)
	a = append(a, pbBytes(3, []byte(issuer))...)
	a = append(a, pbVarint(4, algo)...)
	a = append(a, pbVarint(5, digits)...)
	a = append(a, pbVarint(6, 2)...) // OTP_TOTP
	return a
}

// --- test ---

func TestParseMigrationURI(t *testing.T) {
	uri := buildMigrationURI(totpAccount("alice@example.com", "Example Corp", 2, 1))

	got, err := parseOTPURI(uri)
	if err != nil {
		t.Fatalf("parseOTPURI: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("đọc được %d tài khoản, mong đợi 1", len(got))
	}

	a := got[0]
	checks := []struct {
		field string
		got   any
		want  any
	}{
		{"Name", a.Name, "alice@example.com"},
		{"Issuer", a.Issuer, "Example Corp"},
		{"Algorithm", a.Algorithm, "SHA256"},
		{"Digits", a.Digits, 6},
		{"Type", a.Type, "totp"},
		{"Period", a.Period, 30},
		{"SecretBase32", a.SecretBase32(), testSecretBase32},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, mong đợi %v", c.field, c.got, c.want)
		}
	}
}

func TestParseMigrationURIMultipleAccounts(t *testing.T) {
	uri := buildMigrationURI(
		totpAccount("alice@example.com", "Example Corp", 1, 1),
		totpAccount("bob@example.com", "Other Inc", 3, 2),
	)

	got, err := parseOTPURI(uri)
	if err != nil {
		t.Fatalf("parseOTPURI: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("đọc được %d tài khoản, mong đợi 2", len(got))
	}
	if got[0].Algorithm != "SHA1" || got[0].Digits != 6 {
		t.Errorf("tài khoản 1 = %s/%d chữ số, mong đợi SHA1/6", got[0].Algorithm, got[0].Digits)
	}
	if got[1].Algorithm != "SHA512" || got[1].Digits != 8 {
		t.Errorf("tài khoản 2 = %s/%d chữ số, mong đợi SHA512/8", got[1].Algorithm, got[1].Digits)
	}
	if got[1].Name != "bob@example.com" {
		t.Errorf("tên tài khoản 2 = %q", got[1].Name)
	}
}

func TestParseMigrationDefaults(t *testing.T) {
	// tài khoản chỉ có secret + name: các enum bằng 0 phải rơi về mặc định
	var a []byte
	a = append(a, pbBytes(1, []byte(testSecret))...)
	a = append(a, pbBytes(2, []byte("minimal"))...)

	got, err := parseOTPURI(buildMigrationURI(a))
	if err != nil {
		t.Fatalf("parseOTPURI: %v", err)
	}
	p := got[0]
	if p.Algorithm != "SHA1" || p.Digits != 6 || p.Type != "totp" || p.Period != 30 {
		t.Errorf("mặc định = %s/%d/%s/%ds, mong đợi SHA1/6/totp/30s",
			p.Algorithm, p.Digits, p.Type, p.Period)
	}
}

func TestParseSingleOTPAuthURI(t *testing.T) {
	uri := "otpauth://totp/Example%20Corp:alice@example.com?secret=" + testSecretBase32 +
		"&issuer=Example%20Corp&algorithm=SHA256&digits=8&period=60"

	got, err := parseOTPURI(uri)
	if err != nil {
		t.Fatalf("parseOTPURI: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("đọc được %d tài khoản, mong đợi 1", len(got))
	}

	a := got[0]
	if a.Name != "alice@example.com" || a.Issuer != "Example Corp" {
		t.Errorf("nhãn = %q / %q", a.Issuer, a.Name)
	}
	if a.Algorithm != "SHA256" || a.Digits != 8 || a.Period != 60 {
		t.Errorf("thông số = %s/%d/%ds", a.Algorithm, a.Digits, a.Period)
	}
	if a.SecretBase32() != testSecretBase32 {
		t.Errorf("secret = %q, mong đợi %q", a.SecretBase32(), testSecretBase32)
	}
}

func TestOTPParamsURIRoundTrip(t *testing.T) {
	orig := otpParams{
		Secret:    []byte(testSecret),
		Name:      "alice@example.com",
		Issuer:    "Example Corp",
		Algorithm: "SHA256",
		Digits:    6,
		Type:      "totp",
		Period:    30,
	}

	got, err := parseOTPURI(orig.URI())
	if err != nil {
		t.Fatalf("parseOTPURI(%q): %v", orig.URI(), err)
	}
	a := got[0]
	if a.Name != orig.Name || a.Issuer != orig.Issuer || a.Algorithm != orig.Algorithm ||
		a.Digits != orig.Digits || a.Period != orig.Period || a.SecretBase32() != orig.SecretBase32() {
		t.Errorf("round-trip lệch:\n có  %+v\n cần %+v", a, orig)
	}
}

func TestOTPParamsURIEscapesSpaces(t *testing.T) {
	p := otpParams{
		Secret: []byte(testSecret), Name: "alice smith", Issuer: "Example Corp",
		Algorithm: "SHA1", Digits: 6, Type: "totp", Period: 30,
	}
	uri := p.URI()

	// dấu cách phải là %20 chứ không phải '+', vì một số app TOTP không giải mã '+'
	if strings.Contains(uri, "+") {
		t.Errorf("URI = %q, không được chứa dấu '+'", uri)
	}
	if !strings.Contains(uri, "issuer=Example%20Corp") {
		t.Errorf("URI = %q, mong đợi issuer=Example%%20Corp", uri)
	}
	if !strings.Contains(uri, "/Example%20Corp:alice%20smith?") {
		t.Errorf("URI = %q, nhãn chưa được escape đúng", uri)
	}
}

func TestOTPParamsURIHOTP(t *testing.T) {
	p := otpParams{
		Secret: []byte(testSecret), Name: "alice", Issuer: "Corp",
		Algorithm: "SHA1", Digits: 6, Type: "hotp", Counter: 42,
	}
	uri := p.URI()
	if !strings.HasPrefix(uri, "otpauth://hotp/") {
		t.Errorf("URI = %q, mong đợi scheme otpauth://hotp/", uri)
	}
	if !strings.Contains(uri, "counter=42") {
		t.Errorf("URI = %q, thiếu counter", uri)
	}
	if strings.Contains(uri, "period=") {
		t.Errorf("URI = %q, hotp không nên có period", uri)
	}
}

func TestParseOTPURIErrors(t *testing.T) {
	truncated := buildMigrationURI(totpAccount("alice", "Corp", 2, 1))
	truncated = truncated[:len(truncated)-8] // cắt cụt phần base64

	var noSecret []byte
	noSecret = append(noSecret, pbBytes(2, []byte("thiếu secret"))...)

	tests := map[string]string{
		"scheme sai":           "https://example.com",
		"thiếu data":           "otpauth-migration://offline",
		"data không base64":    "otpauth-migration://offline?data=####",
		"payload cắt cụt":      truncated,
		"tài khoản mất secret": buildMigrationURI(noSecret),
		"otpauth thiếu secret": "otpauth://totp/Corp:alice?issuer=Corp",
		"secret không base32":  "otpauth://totp/Corp:alice?secret=1111111",
	}
	for name, uri := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parseOTPURI(uri); err == nil {
				t.Errorf("mong đợi lỗi với %q", uri)
			}
		})
	}
}

func TestLoadOTPAccountsFromImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "export.png")

	uri := buildMigrationURI(totpAccount("alice@example.com", "Example Corp", 2, 1))
	opt := defaultOptions(path)
	opt.Size = 512
	opt.Level = "Q"
	if err := runEncode(uri, opt); err != nil {
		t.Fatalf("runEncode: %v", err)
	}

	got, err := loadOTPAccounts(path)
	if err != nil {
		t.Fatalf("loadOTPAccounts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("đọc được %d tài khoản, mong đợi 1", len(got))
	}
	if got[0].SecretBase32() != testSecretBase32 {
		t.Errorf("secret = %q, mong đợi %q", got[0].SecretBase32(), testSecretBase32)
	}
}

func TestWriteAccountQRs(t *testing.T) {
	accounts := []otpParams{
		{Secret: []byte(testSecret), Name: "alice@example.com", Issuer: "Example Corp",
			Algorithm: "SHA256", Digits: 6, Type: "totp", Period: 30},
		// trùng nhãn với tài khoản trên: tên file phải được đánh số để không ghi đè
		{Secret: []byte(testSecret), Name: "alice@example.com", Issuer: "Example Corp",
			Algorithm: "SHA1", Digits: 6, Type: "totp", Period: 30},
	}

	dir := t.TempDir()
	files, err := writeAccountQRs(accounts, dir, 256)
	if err != nil {
		t.Fatalf("writeAccountQRs: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("tạo %d file, mong đợi 2", len(files))
	}
	if files[0] == files[1] {
		t.Fatalf("hai tài khoản ghi đè lên cùng một file: %s", files[0])
	}

	// QR xuất ra phải đọc lại được đúng URI ban đầu
	for i, f := range files {
		got, err := decodeFile(f)
		if err != nil {
			t.Fatalf("decodeFile(%s): %v", f, err)
		}
		if len(got) != 1 || got[0] != accounts[i].URI() {
			t.Errorf("%s chứa %v, mong đợi %q", f, got, accounts[i].URI())
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := map[string]string{
		"Example Corp-alice@example.com": "Example-Corp-alice-example.com",
		"OCN-IAM-penguin prod":           "OCN-IAM-penguin-prod",
		"///":                            "account",
		"":                               "account",
		"tài khoản":                      "t-i-kho-n",
	}
	for in, want := range tests {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, mong đợi %q", in, got, want)
		}
	}
}
