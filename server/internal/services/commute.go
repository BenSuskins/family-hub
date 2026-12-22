package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	commute "github.com/bensuskins/family-hub/internal/application/commute"
)

type HuxleyClient struct {
	baseURL string
	token   string
	client  *http.Client
	now     func() time.Time
}

func NewHuxleyClient(baseURL, token string, client *http.Client, now func() time.Time) *HuxleyClient {
	if now == nil {
		now = time.Now
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	httpClient := *client
	httpClient.CheckRedirect = func(request *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
	return &HuxleyClient{baseURL: strings.TrimRight(baseURL, "/"), token: strings.TrimSpace(token), client: &httpClient, now: now}
}

type huxleyBoard struct {
	GeneratedAt   time.Time     `json:"generatedAt"`
	TrainServices []huxleyTrain `json:"trainServices"`
}

type huxleyTrain struct {
	ServiceID               string                `json:"serviceID"`
	Operator                string                `json:"operator"`
	Platform                string                `json:"platform"`
	ScheduledDeparture      string                `json:"std"`
	ExpectedDeparture       string                `json:"etd"`
	IsCancelled             bool                  `json:"isCancelled"`
	DestinationCancelled    bool                  `json:"filterLocationCancelled"`
	CancellationReason      string                `json:"cancelReason"`
	DelayReason             string                `json:"delayReason"`
	SubsequentCallingPoints []huxleyCallingPoints `json:"subsequentCallingPoints"`
}

type huxleyCallingPoints struct {
	CallingPoint []huxleyCallingPoint `json:"callingPoint"`
}

type huxleyCallingPoint struct {
	Code        string `json:"crs"`
	Scheduled   string `json:"st"`
	Expected    string `json:"et"`
	IsCancelled bool   `json:"isCancelled"`
}

func (client *HuxleyClient) FetchTrains(ctx context.Context, originCode, destinationCode string, count int) (commute.Board, error) {
	originCode, originValid := commute.NormalizeStationCode(originCode)
	destinationCode, destinationValid := commute.NormalizeStationCode(destinationCode)
	if !originValid || !destinationValid || count < 1 || count > commute.MaxCommuteTrains {
		return commute.Board{}, commute.ErrInvalidCommuteRequest
	}
	if client.token == "" {
		return commute.Board{}, commute.ErrCommuteUnavailable
	}
	source, err := client.fetchBoard(ctx, originCode, destinationCode, count)
	if err != nil {
		return commute.Board{}, err
	}
	board := commute.Board{
		Origin: commute.Station{Code: originCode}, Destination: commute.Station{Code: destinationCode},
		GeneratedAt: source.GeneratedAt, FetchedAt: client.now().UTC(), Timezone: "Europe/London",
		Trains: make([]commute.Train, 0, len(source.TrainServices)),
	}
	for _, sourceTrain := range source.TrainServices {
		board.Trains = append(board.Trains, sourceTrain.train(destinationCode))
	}
	sort.SliceStable(board.Trains, func(first, second int) bool {
		return commuteDepartureOrder(board.Trains[first].ScheduledDeparture, board.GeneratedAt) <
			commuteDepartureOrder(board.Trains[second].ScheduledDeparture, board.GeneratedAt)
	})
	if len(board.Trains) > count {
		board.Trains = board.Trains[:count]
	}
	return board, nil
}

func (client *HuxleyClient) boardURL(originCode, destinationCode string, count int) (string, error) {
	endpoint, err := url.Parse(fmt.Sprintf("%s/departures/%s/to/%s/%d", client.baseURL, originCode, destinationCode, count))
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return "", commute.ErrCommuteProvider
	}
	query := endpoint.Query()
	query.Set("expand", "true")
	query.Set("timeWindow", "120")
	query.Set("accessToken", client.token)
	endpoint.RawQuery = query.Encode()
	return endpoint.String(), nil
}

func (client *HuxleyClient) fetchBoard(ctx context.Context, originCode, destinationCode string, count int) (huxleyBoard, error) {
	address, err := client.boardURL(originCode, destinationCode, count)
	if err != nil {
		return huxleyBoard{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return huxleyBoard{}, commute.ErrCommuteProvider
	}
	response, err := client.client.Do(request)
	if err != nil {
		return huxleyBoard{}, commuteRequestError(err)
	}
	defer cleanup.Close(response.Body)
	if response.StatusCode != http.StatusOK {
		return huxleyBoard{}, commute.ErrCommuteProvider
	}
	const maximumBodyBytes = 2 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumBodyBytes+1))
	if err != nil {
		return huxleyBoard{}, commuteRequestError(err)
	}
	var source huxleyBoard
	if len(data) > maximumBodyBytes || json.Unmarshal(data, &source) != nil || source.GeneratedAt.IsZero() {
		return huxleyBoard{}, commute.ErrCommuteProvider
	}
	return source, nil
}

func (source huxleyTrain) train(destinationCode string) commute.Train {
	train := commute.Train{
		ServiceID: source.ServiceID, Operator: source.Operator,
		Platform:           optionalCommuteText(source.Platform),
		ScheduledDeparture: commuteClock(source.ScheduledDeparture),
		ExpectedDeparture:  commuteEstimate(source.ExpectedDeparture, source.ScheduledDeparture),
		CancellationReason: optionalCommuteText(source.CancellationReason),
		DelayReason:        optionalCommuteText(source.DelayReason),
	}
	arrival, cancelledStop := source.arrival(destinationCode)
	train.ScheduledArrival = commuteClock(arrival.Scheduled)
	train.ExpectedArrival = commuteEstimate(arrival.Expected, arrival.Scheduled)
	reported := func(status string) bool {
		return strings.EqualFold(source.ExpectedDeparture, status) || strings.EqualFold(arrival.Expected, status)
	}
	switch {
	case source.IsCancelled || source.DestinationCancelled || cancelledStop || reported("Cancelled"):
		train.Status = "cancelled"
		train.ExpectedDeparture, train.ExpectedArrival = nil, nil
	case reported("Delayed") ||
		commuteTimeIsLater(train.ExpectedDeparture, train.ScheduledDeparture) || commuteTimeIsLater(train.ExpectedArrival, train.ScheduledArrival):
		train.Status = "delayed"
	case train.ExpectedDeparture != nil:
		train.Status = "on_time"
	default:
		train.Status = "unknown"
	}
	return train
}

// arrival returns the last call at the destination, and whether any call there
// is cancelled.
func (source huxleyTrain) arrival(destinationCode string) (arrival huxleyCallingPoint, cancelled bool) {
	for _, group := range source.SubsequentCallingPoints {
		for _, point := range group.CallingPoint {
			if point.Code == destinationCode {
				arrival = point
				cancelled = cancelled || point.IsCancelled
			}
		}
	}
	return arrival, cancelled
}

func commuteRequestError(err error) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return commute.ErrCommuteTimeout
	}
	// HTTP errors can contain the request URL and its access token.
	return commute.ErrCommuteProvider
}

func optionalCommuteText(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func commuteEstimate(estimate, scheduled string) *string {
	if strings.EqualFold(strings.TrimSpace(estimate), "On time") {
		return commuteClock(scheduled)
	}
	return commuteClock(estimate)
}

func commuteClock(value string) *string {
	value = strings.TrimSpace(value)
	if len(value) != 5 {
		return nil
	}
	if _, err := time.Parse("15:04", value); err != nil {
		return nil
	}
	return &value
}

func commuteMinutes(value string) int {
	return int(value[0]-'0')*600 + int(value[1]-'0')*60 + int(value[3]-'0')*10 + int(value[4]-'0')
}

func commuteTimeIsLater(expected, scheduled *string) bool {
	if expected == nil || scheduled == nil {
		return false
	}
	difference := (commuteMinutes(*expected) - commuteMinutes(*scheduled) + 1440) % 1440
	return difference > 0 && difference < 720
}

func commuteDepartureOrder(scheduled *string, generatedAt time.Time) int {
	if scheduled == nil {
		return 1440
	}
	// Boards span two hours. The nearest clock occurrence keeps delayed trains
	// before midnight ahead of departures after midnight.
	location, err := time.LoadLocation("Europe/London")
	if err == nil {
		generatedAt = generatedAt.In(location)
	}
	currentMinute := generatedAt.Hour()*60 + generatedAt.Minute()
	return (commuteMinutes(*scheduled)-currentMinute+2160)%1440 - 720
}
