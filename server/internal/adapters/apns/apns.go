package apns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/cleanup"
	"github.com/golang-jwt/jwt/v5"
)

type Sender struct {
	key                  *ecdsa.PrivateKey
	keyID, teamID, topic string
	client               *http.Client
	endpoint             func(string) string
	mutex                sync.Mutex
	providerToken        string
	tokenCreated         time.Time
}

func NewSender(keyID, teamID, topic string, privateKey []byte, client *http.Client) (*Sender, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM(privateKey)
	if err != nil {
		return nil, fmt.Errorf("reading APNs private key: %w", err)
	}
	if key.Curve != elliptic.P256() {
		return nil, errors.New("APNs requires a P-256 private key")
	}
	if keyID == "" || teamID == "" || topic == "" {
		return nil, errors.New("APNs key ID, team ID, and topic are required")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Sender{
		key:    key,
		keyID:  keyID,
		teamID: teamID,
		topic:  topic,
		client: client,
		endpoint: func(environment string) string {
			if environment == "sandbox" {
				return "https://api.sandbox.push.apple.com"
			}
			return "https://api.push.apple.com"
		},
	}, nil
}

func (s *Sender) authorization(now time.Time) (string, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.providerToken != "" && now.Sub(s.tokenCreated) < 50*time.Minute {
		return s.providerToken, nil
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:   s.teamID,
		IssuedAt: jwt.NewNumericDate(now),
	})
	token.Header["kid"] = s.keyID
	signed, err := token.SignedString(s.key)
	if err != nil {
		return "", fmt.Errorf("signing APNs provider token: %w", err)
	}
	s.providerToken, s.tokenCreated = signed, now
	return s.providerToken, nil
}

func (s *Sender) Send(
	ctx context.Context,
	device notifications.Device,
	summary notifications.ChoreReminderSummary,
	deliveryID string,
	expires time.Time,
) error {
	return s.SendMessage(ctx, device, summary.Message(), deliveryID, expires)
}

func (s *Sender) SendMessage(
	ctx context.Context,
	device notifications.Device,
	message notifications.PushMessage,
	deliveryID string,
	expires time.Time,
) error {
	if !time.Now().Before(expires) {
		return &notifications.PushError{Reason: "notification expired"}
	}
	authorization, err := s.authorization(time.Now())
	if err != nil {
		return err
	}
	request, err := s.newRequest(ctx, device, message, deliveryID, expires)
	if err != nil {
		return err
	}
	request.Header.Set("authorization", "bearer "+authorization)
	response, err := s.client.Do(request)
	if err != nil {
		return &notifications.PushError{Reason: "transport failure", Retry: true}
	}
	defer cleanup.Close(response.Body)
	if response.StatusCode == http.StatusOK {
		safehttp.Drain(response.Body)
		return nil
	}
	return readRejection(response)
}

func readRejection(response *http.Response) *notifications.PushError {
	var failure struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&failure); err != nil {
		failure.Reason = "invalid response"
	}
	invalid := response.StatusCode == 410 || failure.Reason == "BadDeviceToken" ||
		failure.Reason == "DeviceTokenNotForTopic"
	return &notifications.PushError{
		Reason:        failure.Reason,
		InvalidDevice: invalid,
		Retry:         response.StatusCode == 429 || response.StatusCode >= 500,
	}
}

func (s *Sender) newRequest(
	ctx context.Context,
	device notifications.Device,
	message notifications.PushMessage,
	deliveryID string,
	expires time.Time,
) (*http.Request, error) {
	payload, err := json.Marshal(map[string]any{
		"aps": map[string]any{
			"alert":     map[string]string{"title": message.Title, "body": message.Body},
			"sound":     "default",
			"thread-id": message.ThreadID,
		},
		"url": message.URL,
	})
	if err != nil {
		return nil, errors.New("failed to encode APNs payload")
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		s.endpoint(device.Environment)+"/3/device/"+device.Token,
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, errors.New("failed to create APNs request")
	}
	request.Header.Set("content-type", "application/json")
	request.Header.Set("apns-topic", s.topic)
	request.Header.Set("apns-push-type", "alert")
	request.Header.Set("apns-priority", "10")
	request.Header.Set("apns-id", deliveryID)
	request.Header.Set("apns-collapse-id", deliveryID)
	request.Header.Set("apns-expiration", strconv.FormatInt(expires.Unix(), 10))
	return request, nil
}
