package apns

import (
	"bytes"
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
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/cleanup"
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
	block, _ := pem.Decode(privateKey)
	if block == nil {
		return nil, errors.New("APNs key must be a PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("invalid APNs private key")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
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
	header, err := json.Marshal(map[string]string{"alg": "ES256", "kid": s.keyID})
	if err != nil {
		return "", errors.New("failed to encode APNs token header")
	}
	claims, err := json.Marshal(map[string]any{"iss": s.teamID, "iat": now.Unix()})
	if err != nil {
		return "", errors.New("failed to encode APNs token claims")
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	first, second, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	if err != nil {
		return "", errors.New("failed to sign APNs provider token")
	}
	signature := make([]byte, 64)
	first.FillBytes(signature[:32])
	second.FillBytes(signature[32:])
	s.providerToken = unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
	s.tokenCreated = now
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
	request, err := s.newRequest(ctx, device, map[string]any{
		"aps": map[string]any{
			"alert":     map[string]string{"title": message.Title, "body": message.Body},
			"sound":     "default",
			"thread-id": message.ThreadID,
		},
		"url": message.URL,
	})
	if err != nil {
		return err
	}
	request.Header.Set("apns-topic", s.topic)
	request.Header.Set("apns-push-type", "alert")
	request.Header.Set("apns-priority", "10")
	request.Header.Set("apns-id", deliveryID)
	request.Header.Set("apns-collapse-id", deliveryID)
	request.Header.Set("apns-expiration", strconv.FormatInt(expires.Unix(), 10))
	return s.deliver(request)
}

// RefreshWidgets asks WidgetKit to reload the app's widgets. See
// https://developer.apple.com/documentation/widgetkit/updating-widgets-with-widgetkit-push-notifications
func (s *Sender) RefreshWidgets(ctx context.Context, device notifications.Device) error {
	request, err := s.newRequest(ctx, device, map[string]any{"aps": map[string]bool{"content-changed": true}})
	if err != nil {
		return err
	}
	request.Header.Set("apns-topic", s.topic+".push-type.widgets")
	request.Header.Set("apns-push-type", "widgets")
	return s.deliver(request)
}

func (s *Sender) deliver(request *http.Request) error {
	authorization, err := s.authorization(time.Now())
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
	content any,
) (*http.Request, error) {
	payload, err := json.Marshal(content)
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
	return request, nil
}
