package pay

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestVerifyOK(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{"order_no":"A1","status":"SUCCESS"}`)
	now := time.Unix(1_800_000_000, 0)
	ts := now.Unix()

	err := Verify(secret, strconv.FormatInt(ts, 10), Signature(secret, ts, body), body, 5*time.Minute, now)
	if err != nil {
		t.Fatalf("合法签名应通过，got %v", err)
	}
}

func TestVerifyTamperedBody(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{"order_no":"A1","amount":"1.00"}`)
	ts := int64(1_800_000_000)
	sig := Signature(secret, ts, body)

	tampered := []byte(`{"order_no":"A1","amount":"0.01"}`)
	if err := Verify(secret, strconv.FormatInt(ts, 10), sig, tampered, 0, time.Unix(ts, 0)); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("改报文应验签失败，got %v", err)
	}
}

func TestVerifyWrongSecret(t *testing.T) {
	body := []byte(`{}`)
	ts := int64(1_800_000_000)
	sig := Signature("secret-a", ts, body)

	if err := Verify("secret-b", strconv.FormatInt(ts, 10), sig, body, 0, time.Unix(ts, 0)); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("换密钥应验签失败，got %v", err)
	}
}

func TestVerifyTimestampWindow(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{}`)
	ts := int64(1_800_000_000)
	sig := Signature(secret, ts, body)

	// 6 分钟后才到达：超出 5 分钟窗口
	late := time.Unix(ts+360, 0)
	if err := Verify(secret, strconv.FormatInt(ts, 10), sig, body, 5*time.Minute, late); !errors.Is(err, ErrTimestampExpired) {
		t.Fatalf("过期时间戳应被拒，got %v", err)
	}
	// 时钟略快 1 分钟：仍在窗口内
	early := time.Unix(ts-60, 0)
	if err := Verify(secret, strconv.FormatInt(ts, 10), sig, body, 5*time.Minute, early); err != nil {
		t.Fatalf("窗口内应通过，got %v", err)
	}
}

func TestVerifyMalformedInput(t *testing.T) {
	if err := Verify("s", "not-a-number", "abc", []byte(`{}`), 0, time.Now()); !errors.Is(err, ErrTimestampInvalid) {
		t.Fatalf("非法时间戳应报 ErrTimestampInvalid，got %v", err)
	}
	if err := Verify("s", "1800000000", "zzzz", []byte(`{}`), 0, time.Now()); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("非法 hex 应报 ErrSignatureMismatch，got %v", err)
	}
}
