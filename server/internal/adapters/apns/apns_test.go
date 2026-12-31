package apns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestAPNsSendsSignedAlertAndClassifiesRejections(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	assert.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	assert.NoError(t, err)
	privateKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
	status := 200
	reason := ""
	expires := time.Now().Add(5 * time.Minute).Truncate(time.Second)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.ProtoMajor != 2 {
			t.Error("APNs requires HTTP/2")
		}
		if request.URL.Path != "/3/device/abcdef" || request.Header.Get("apns-topic") != "uk.co.suskins.familyhub" || request.Header.Get("apns-push-type") != "alert" || request.Header.Get("apns-id") != "delivery-id" || request.Header.Get("apns-expiration") != strconv.FormatInt(expires.Unix(), 10) {
			t.Errorf("unexpected APNs request")
		}
		checkProviderToken(t, &key.PublicKey, request)
		checkAlertPayload(t, request)
		writer.WriteHeader(status)
		if status != 200 {
			assert.Check(t, json.NewEncoder(writer).Encode(map[string]string{"reason": reason}))
		}
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	sender, err := NewSender("key-id", "team-id", "uk.co.suskins.familyhub", privateKey, server.Client())
	assert.NoError(t, err)
	sender.endpoint = func(string) string { return server.URL }
	device := notifications.Device{Token: "abcdef", Environment: "sandbox"}
	assert.NoError(t, sender.Send(context.Background(), device, notifications.ChoreReminderSummary{Count: 3, Tasks: []notifications.ChoreReminderTask{{Assignee: "Ben", Name: "Empty bins"}}}, "delivery-id", expires))
	for _, example := range []struct {
		status         int
		reason         string
		invalid, retry bool
	}{{410, "Unregistered", true, false}, {400, "BadDeviceToken", true, false}, {403, "InvalidProviderToken", false, false}, {429, "TooManyRequests", false, true}, {503, "ServiceUnavailable", false, true}} {
		status, reason = example.status, example.reason
		err := sender.Send(context.Background(), device, notifications.ChoreReminderSummary{Count: 3, Tasks: []notifications.ChoreReminderTask{{Assignee: "Ben", Name: "Empty bins"}}}, "delivery-id", expires)
		var failure *notifications.PushError
		if !errors.As(err, &failure) || failure.InvalidDevice != example.invalid || failure.Retry != example.retry {
			t.Fatalf("%s: %v", reason, err)
		}
	}
}

func checkProviderToken(t *testing.T, key *ecdsa.PublicKey, request *http.Request) {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(request.Header.Get("authorization"), "bearer "), ".")
	if len(parts) != 3 {
		t.Error("missing provider token")
		return
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	assert.Check(t, err)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(signature) != 64 || !ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Error("invalid ES256 signature")
	}
}

func checkAlertPayload(t *testing.T, request *http.Request) {
	t.Helper()
	data, err := io.ReadAll(request.Body)
	assert.Check(t, err)
	var payload struct {
		APS struct {
			Alert struct {
				Title string `json:"title"`
				Body  string `json:"body"`
			} `json:"alert"`
		} `json:"aps"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Error(err)
	}
	if payload.APS.Alert.Title != "Chore reminder" || !strings.Contains(payload.APS.Alert.Body, "Ben: Empty bins") || payload.URL != "familyhub://today" {
		t.Errorf("payload: %s", data)
	}
}

func TestWidgetPushCarriesNoHouseholdData(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	assert.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	assert.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		checkProviderToken(t, &key.PublicKey, request)
		body, err := io.ReadAll(request.Body)
		assert.Check(t, err)
		if string(body) != `{"aps":{"content-changed":true}}` {
			t.Errorf("payload: %s", body)
		}
		if request.URL.Path != "/3/device/abcdef" || request.Header.Get("apns-push-type") != "widgets" ||
			request.Header.Get("apns-topic") != "uk.co.suskins.familyhub.push-type.widgets" {
			t.Errorf("request: %s %v", request.URL.Path, request.Header)
		}
	}))
	defer server.Close()
	sender, err := NewSender("key-id", "team-id", "uk.co.suskins.familyhub", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}), server.Client())
	assert.NoError(t, err)
	sender.endpoint = func(string) string { return server.URL }
	assert.NoError(t, sender.RefreshWidgets(context.Background(), notifications.Device{Token: "abcdef", Environment: "sandbox"}))
}
