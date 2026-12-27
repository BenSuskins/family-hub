package commute

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const MaxCommuteTrains = 10

var (
	ErrCommuteUnavailable    = errors.New("train provider is not configured")
	ErrCommuteProvider       = errors.New("train provider is unavailable")
	ErrCommuteTimeout        = errors.New("train provider timed out")
	ErrInvalidCommuteRequest = errors.New("invalid commute route or count")
)

type Provider interface {
	FetchTrains(context.Context, string, string, int) (Board, error)
}

func NormalizeStationCode(value string) (string, bool) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 3 {
		return "", false
	}
	for _, character := range value {
		if character < 'A' || character > 'Z' {
			return "", false
		}
	}
	return value, true
}

type commuteCacheKey struct {
	origin      string
	destination string
	count       int
}

type commuteCacheEntry struct {
	board     Board
	expiresAt time.Time
}

type Service struct {
	client Provider
	now    func() time.Time
	mutex  sync.Mutex
	cache  map[commuteCacheKey]commuteCacheEntry
}

func New(client Provider, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{client: client, now: now, cache: make(map[commuteCacheKey]commuteCacheEntry)}
}

func (s *Service) FetchTrains(ctx context.Context, origin, destination string, count int) (Board, error) {
	origin, originValid := NormalizeStationCode(origin)
	destination, destinationValid := NormalizeStationCode(destination)
	if !originValid || !destinationValid || count < 1 || count > MaxCommuteTrains {
		return Board{}, ErrInvalidCommuteRequest
	}
	key := commuteCacheKey{origin: origin, destination: destination, count: count}
	s.mutex.Lock()
	entry, exists := s.cache[key]
	s.mutex.Unlock()
	if exists && s.now().Before(entry.expiresAt) {
		return copyBoard(entry.board), nil
	}
	board, err := s.client.FetchTrains(ctx, origin, destination, count)
	if err != nil {
		return Board{}, err
	}
	board.FetchedAt = s.now().UTC()
	s.mutex.Lock()
	s.cache[key] = commuteCacheEntry{board: copyBoard(board), expiresAt: board.FetchedAt.Add(30 * time.Second)}
	s.mutex.Unlock()
	return copyBoard(board), nil
}

func copyBoard(board Board) Board {
	if board.Trains == nil {
		return board
	}
	board.Trains = append([]Train{}, board.Trains...)
	copyString := func(value *string) *string {
		if value == nil {
			return nil
		}
		result := *value
		return &result
	}
	for index := range board.Trains {
		train := &board.Trains[index]
		train.Platform = copyString(train.Platform)
		train.ScheduledDeparture = copyString(train.ScheduledDeparture)
		train.ExpectedDeparture = copyString(train.ExpectedDeparture)
		train.ScheduledArrival = copyString(train.ScheduledArrival)
		train.ExpectedArrival = copyString(train.ExpectedArrival)
		train.CancellationReason = copyString(train.CancellationReason)
		train.DelayReason = copyString(train.DelayReason)
	}
	return board
}
