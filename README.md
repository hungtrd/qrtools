# qrtools

Công cụ dòng lệnh viết bằng Go:

- **`encode`** — tạo ảnh QR (PNG/JPG) từ một chuỗi
- **`decode`** — đọc nội dung mã QR từ đường dẫn ảnh
- **`totp`** — trích secret TOTP từ QR export của Google Authenticator

## Cài đặt

```bash
# build vào bin/qrtools
make build

# hoặc cài vào $GOPATH/bin
go install github.com/hungtrd/qrtools@latest
```

Yêu cầu Go 1.25 trở lên.

## Sử dụng

### Tạo mã QR

```bash
qrtools encode -o qr.png "https://example.com"
qrtools encode -o qr.jpg -s 512 -l H --fg '#1a1a1a' --bg '#ffffff' "Xin chào Việt Nam"
```

Định dạng ảnh được suy ra từ đuôi file trong `--output`: `.png`, `.jpg` hoặc `.jpeg`.

| Flag | Mặc định | Ý nghĩa |
|---|---|---|
| `-o, --output` | `qr.png` | Đường dẫn file ảnh xuất ra (`.png`/`.jpg`/`.jpeg`) |
| `-s, --size` | `256` | Cạnh của ảnh, tính bằng pixel |
| `-l, --level` | `M` | Mức sửa lỗi: `L` (~7%), `M` (~15%), `Q` (~25%), `H` (~30%) |
| `--fg` | `#000000` | Màu của mã QR, dạng hex (`#RGB`, `#RRGGBB` hoặc `#RRGGBBAA`) |
| `--bg` | `#ffffff` | Màu nền, cùng định dạng với `--fg` |
| `--quality` | `90` | Chất lượng JPEG từ 1 đến 100 (bỏ qua với PNG) |
| `--no-border` | `false` | Bỏ viền trắng (quiet zone) quanh mã QR |

Vài lưu ý:

- JPEG không có kênh alpha, nên ảnh được ghép lên nền trắng trước khi lưu. Cần nền trong suốt thì dùng PNG.
- Mức sửa lỗi càng cao thì mã càng chống chịu tốt khi bị che/mờ, nhưng mã cũng dày hơn.
- Nên giữ quiet zone (không dùng `--no-border`) nếu ảnh sẽ được in hoặc quét bằng điện thoại.

### Đọc mã QR

```bash
qrtools decode qr.png
qrtools decode ./images/ticket.jpg
```

Nội dung được in ra **stdout**, thông báo phụ in ra stderr, nên có thể pipe thoải mái:

```bash
url=$(qrtools decode qr.png)
```

Hỗ trợ ảnh PNG, JPG và GIF. Nếu ảnh chứa nhiều mã QR, mỗi nội dung được in trên một dòng. Không tìm thấy mã QR nào thì lệnh báo lỗi và thoát với mã 1.

### Trích secret TOTP

Khi export từ Google Authenticator, QR sinh ra chứa URI `otpauth-migration://offline?data=…`
— một protobuf gói trong base64, không phải secret trực tiếp. Lệnh `totp` bóc lớp đó ra:

```bash
# từ ảnh chụp màn hình QR export
qrtools totp export.png

# hoặc dán thẳng URI đã có
qrtools totp 'otpauth-migration://offline?data=CjMKFDPz...'
```

```
[1] OCN-IAM: penguin prod
    secret     GPZ6CWCCLN7PDOF43V5SAXOJZC5NCZJ4
    thông số   SHA256, 6 chữ số, chu kỳ 30s
    uri        otpauth://totp/OCN-IAM:penguin%20prod?algorithm=SHA256&digits=6&...
```

Nhận cả `otpauth-migration://` (nhiều tài khoản) lẫn `otpauth://` (một tài khoản).

| Flag | Mặc định | Ý nghĩa |
|---|---|---|
| `--qr-dir` | — | Xuất mỗi tài khoản thành một file QR `otpauth://` riêng trong thư mục này |
| `-s, --size` | `256` | Kích thước các QR xuất bởi `--qr-dir` |

`--qr-dir` hữu ích khi cần chuyển từng tài khoản sang app khác bằng cách quét lại:

```bash
qrtools totp export.png --qr-dir ./accounts
# ./accounts/OCN-IAM-penguin-prod.png ...
```

Vài điểm dễ vấp:

- Secret trong protobuf là **bytes thô**, phải encode base32 (bỏ padding `=`) thì app mới nhận. Lệnh này làm sẵn.
- Nhớ giữ đúng **thuật toán và số chữ số**. Google Authenticator hay dùng SHA1/6 số, nhưng không phải lúc nào cũng vậy — nhập thiếu thông số này thì mã sinh ra sẽ sai. Dùng nguyên URI ở cột `uri` là chắc nhất.
- Secret in ra màn hình đủ để sinh mã OTP. Cẩn thận với lịch sử shell, log CI và ảnh chụp màn hình; nếu là tài khoản production thì nên rotate lại MFA sau khi migrate xong.

## Thư viện sử dụng

| Thư viện | Dùng để |
|---|---|
| [`spf13/cobra`](https://github.com/spf13/cobra) | Khung CLI |
| [`skip2/go-qrcode`](https://github.com/skip2/go-qrcode) | Tạo mã QR |
| [`makiuchi-d/gozxing`](https://github.com/makiuchi-d/gozxing) | Đọc mã QR (bản port thuần Go của ZXing) |

> **Vì sao dùng gozxing để đọc thay cho `liyue201/goqr`?**
> `goqr` giải mã sai mã QR chỉ chứa chữ số: hàm `numericTuple` trong `decoding.go`
> nối chữ số theo thứ tự ngược trong từng nhóm 3, khiến `0912345678` bị đọc thành
> `1904327658`. Lỗi này âm thầm, không báo lỗi gì, nên rất nguy hiểm với số điện
> thoại hay số tài khoản. `gozxing` đọc đúng và cũng khoẻ hơn với ảnh chụp bị
> nghiêng/mờ. Test `testdata/phone.png` giữ vai trò chống hồi quy cho trường hợp này.

## Phát triển

```bash
make build   # build vào bin/qrtools
make test    # chạy unit test
make fmt     # gofmt
make vet     # go vet
make run ARGS='encode -o qr.png "hello"'
make clean
```

Test bao gồm round-trip encode → decode cho cả PNG lẫn JPG (chuỗi ASCII, tiếng Việt
có dấu, URL dài, chuỗi toàn số), đọc ảnh mẫu trong `testdata/`, ảnh ghép nhiều mã QR,
phân tích payload migration (nhiều tài khoản, giá trị mặc định, payload hỏng), và các
trường hợp lỗi (file không tồn tại, file không phải ảnh, ảnh không có mã QR).

Test của `totp` dựng payload protobuf ngay trong test với secret mẫu của RFC 6238
(`12345678901234567890`), nên repo không chứa secret thật nào.

Việc đọc protobuf `MigrationPayload` được làm bằng một bộ phân tích wire format
khoảng 50 dòng trong `totp.go`, không cần `protoc` hay dependency protobuf — schema
của Google Authenticator nhỏ và ổn định:

```
message OtpParameters { bytes secret=1; string name=2; string issuer=3;
                        Algorithm algorithm=4; DigitCount digits=5;
                        OtpType type=6; int64 counter=7; }
message MigrationPayload { repeated OtpParameters otp_parameters=1;
                           int32 version=2; int32 batch_size=3; int32 batch_index=4; }
```
