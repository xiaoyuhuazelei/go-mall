// Package pay 提供支付网关回调的签名与校验。
//
// 签名方案（模拟主流网关）：
//
//	X-Pay-Timestamp: 10 位 unix 秒
//	X-Pay-Signature: hex(HMAC-SHA256(secret, timestamp + "." + rawBody))
//
// 时间戳进签名是为了防重放：同一条合法报文被截获后，过了时间窗口就失效。
// 真实网关还会带 nonce 或证书序列号，这里保持最小可用。
package pay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrTimestampInvalid 时间戳缺失或不是整数。
	ErrTimestampInvalid = errors.New("pay: 时间戳非法")
	// ErrTimestampExpired 时间戳超出允许的时钟偏差。
	ErrTimestampExpired = errors.New("pay: 时间戳超出允许范围")
	// ErrSignatureMismatch 签名不匹配（密钥不对、报文被改、签名非法）。
	ErrSignatureMismatch = errors.New("pay: 签名不匹配")
)

// Signature 计算签名。
func Signature(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify 校验时间戳与签名。maxSkew <= 0 时不校验时间窗口（仅测试/调试用）。
func Verify(secret, timestamp, signature string, body []byte, maxSkew time.Duration, now time.Time) error {
	ts, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return ErrTimestampInvalid
	}
	if maxSkew > 0 {
		diff := now.Sub(time.Unix(ts, 0))
		if diff > maxSkew || diff < -maxSkew {
			return ErrTimestampExpired
		}
	}

	got, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return ErrSignatureMismatch
	}
	want, err := hex.DecodeString(Signature(secret, ts, body))
	if err != nil {
		return ErrSignatureMismatch
	}
	if !hmac.Equal(got, want) {
		return ErrSignatureMismatch
	}
	return nil
}
