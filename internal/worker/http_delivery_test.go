package worker

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"webhook-engine/internal/database"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestSendWebhookPassesPayloadAndSignature(t *testing.T) {
	payload := `{"id":"evt_1","amount":42}`
	job := database.DeliveryTask{
		EventID: "evt_1", EventType: "payment.succeeded", Payload: payload,
		TargetURL: "https://hooks.example.test/webhook", SecretKey: "whsec_test",
	}
	client := &http.Client{Transport: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != payload {
			t.Errorf("request payload = %q, want %q", body, payload)
		}
		if request.Header.Get("X-Webhook-Event") != job.EventType || request.Header.Get("X-Webhook-Event-ID") != job.EventID {
			t.Errorf("webhook event headers are missing or incorrect")
		}
		mac := hmac.New(sha256.New, []byte(job.SecretKey))
		_, _ = mac.Write([]byte(payload))
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if got := request.Header.Get("X-Webhook-Signature"); got != expected {
			t.Errorf("signature = %q, want %q", got, expected)
		}
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    request,
		}, nil
	})}

	status, err := sendWebhook(context.Background(), client, job)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", status, http.StatusNoContent)
	}
}

func TestPrivateAndReservedAddressesAreBlocked(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "::1", "fc00::1", "2001:db8::1",
	}
	for _, value := range blocked {
		if isPublicAddress(netip.MustParseAddr(value)) {
			t.Errorf("address %s was allowed", value)
		}
	}
	if !isPublicAddress(netip.MustParseAddr("1.1.1.1")) {
		t.Error("public address was blocked")
	}
}
