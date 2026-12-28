package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const (
	defaultConnectTimeout = 5 * time.Second
	defaultOpTimeout      = 5 * time.Second
	defaultQuiesceTimeout = 5 * time.Second
)

// Message represents an inbound MQTT message.
type Message struct {
	Topic    string
	Payload  []byte
	Retained bool
}

// MessageHandler processes an inbound MQTT message.
type MessageHandler func(Message)

// ConnectOptions configures a broker connection attempt.
type ConnectOptions struct {
	Timeout          time.Duration
	Server           string
	Token            string
	Retry            bool
	RetryInterval    time.Duration
	OnConnect        func()
	OnReconnecting   func()
	OnConnectionLost func(error)
}

// Broker is the seam isolating the session module from the underlying MQTT client library.
type Broker interface {
	Connect(ctx context.Context, opts ConnectOptions) error
	Subscribe(ctx context.Context, topic string, handler MessageHandler) error
	Unsubscribe(ctx context.Context, topics ...string) error
	Disconnect(quiesce time.Duration)
}

// Config configures a Session.
type Config struct {
	IncludeRetained bool
	Server          string
	Token           string
	Broker          Broker
	Logger          *slog.Logger
	ConnectTimeout  time.Duration
	OpTimeout       time.Duration
	QuiesceTimeout  time.Duration
	RetryInterval   time.Duration
}

// Session manages MQTT subscribe and unsubscribe lifecycles over a Broker seam.
type Session struct {
	includeRetained bool
	server          string
	token           string
	broker          Broker
	logger          *slog.Logger
	connectTimeout  time.Duration
	opTimeout       time.Duration
	quiesceTimeout  time.Duration
	retryInterval   time.Duration
}

// New constructs a Session with safe defaults for unset dependencies and timeouts.
func New(cfg Config) *Session {
	broker := cfg.Broker
	if broker == nil {
		broker = NewPahoBroker()
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	connectTimeout := cfg.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = defaultConnectTimeout
	}

	opTimeout := cfg.OpTimeout
	if opTimeout <= 0 {
		opTimeout = defaultOpTimeout
	}

	quiesceTimeout := cfg.QuiesceTimeout
	if quiesceTimeout <= 0 {
		quiesceTimeout = defaultQuiesceTimeout
	}

	return &Session{
		includeRetained: cfg.IncludeRetained,
		server:          cfg.Server,
		token:           cfg.Token,
		broker:          broker,
		logger:          logger,
		connectTimeout:  connectTimeout,
		opTimeout:       opTimeout,
		quiesceTimeout:  quiesceTimeout,
		retryInterval:   cfg.RetryInterval,
	}
}

// Subscribe connects with retry, deduplicates and subscribes topics on every connect,
// dispatches inbound messages, and performs bounded unsubscribe and disconnect on ctx cancellation.
func (s *Session) Subscribe(ctx context.Context, topics []string, handler MessageHandler) error {
	deduped := dedupeTopics(topics)
	if len(deduped) == 0 {
		return errors.New("topics cannot be empty")
	}
	if handler == nil {
		return errors.New("message handler cannot be nil")
	}
	if ctx.Err() != nil {
		return nil
	}

	onMessage := func(msg Message) {
		if (msg.Retained && !s.includeRetained) || ctx.Err() != nil {
			return
		}
		handler(msg)
	}

	// Coalesce reconnect notifications. Only the session loop owns retries.
	connected := make(chan struct{}, 1)
	onConnect := func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	}
	err := s.broker.Connect(ctx, ConnectOptions{
		Timeout:       s.connectTimeout,
		Server:        s.server,
		Token:         s.token,
		Retry:         true,
		RetryInterval: s.retryInterval,
		OnConnect:     onConnect,
		OnReconnecting: func() {
			s.logger.Info("reconnecting")
		},
		OnConnectionLost: func(lostErr error) {
			s.logger.Warn("connection lost", "err", lostErr)
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("connect error: %w", err)
	}
	defer s.broker.Disconnect(s.quiesceTimeout)

	s.maintainSubscriptions(ctx, connected, deduped, onMessage)

	unsubCtx, cancel := context.WithTimeout(context.Background(), s.opTimeout)
	defer cancel()
	if err := s.broker.Unsubscribe(unsubCtx, deduped...); err != nil {
		s.logger.Warn("unsubscribe failed", "topics", deduped, "err", err)
	}

	return nil
}

// Unsubscribe connects once with a bounded timeout, unsubscribes deduplicated topics times times,
// and always disconnects before returning.
func (s *Session) Unsubscribe(ctx context.Context, topics []string, times uint) error {
	deduped := dedupeTopics(topics)
	if len(deduped) == 0 {
		return errors.New("topics cannot be empty")
	}
	if times == 0 {
		return errors.New("times must be greater than 0")
	}

	connectCtx, cancel := context.WithTimeout(ctx, s.connectTimeout)
	defer cancel()

	err := s.broker.Connect(connectCtx, ConnectOptions{
		Server: s.server,
		Token:  s.token,
		Retry:  false,
		OnConnect: func() {
			s.logger.Info("connected", "server", s.server)
		},
	})
	if err != nil {
		return fmt.Errorf("connect error: %w", err)
	}
	defer s.broker.Disconnect(s.quiesceTimeout)

	for range times {
		opCtx, opCancel := context.WithTimeout(ctx, s.opTimeout)
		err := s.broker.Unsubscribe(opCtx, deduped...)
		opCancel()
		if err != nil {
			return fmt.Errorf("unsubscribe %v error: %w", deduped, err)
		}
	}

	return nil
}

func dedupeTopics(topics []string) []string {
	seen := make(map[string]struct{}, len(topics))
	result := make([]string, 0, len(topics))
	for _, topic := range topics {
		if _, ok := seen[topic]; ok {
			continue
		}
		seen[topic] = struct{}{}
		result = append(result, topic)
	}
	return result
}

func (s *Session) maintainSubscriptions(ctx context.Context, connected <-chan struct{}, topics []string, handler MessageHandler) {
	var pending []string
	var retry <-chan time.Time
	var delay time.Duration
	for {
		select {
		case <-ctx.Done():
			return
		case <-connected:
			s.logger.Info("connected", "server", s.server)
			pending = topics
			delay = s.retryInterval
			if delay <= 0 {
				delay = time.Second
			}
			delay = min(delay, time.Minute)
		case <-retry:
		}
		retry = nil
		var failed []string
		for _, topic := range pending {
			if ctx.Err() != nil {
				return
			}
			subCtx, cancel := context.WithTimeout(ctx, s.opTimeout)
			err := s.broker.Subscribe(subCtx, topic, handler)
			cancel()
			if err != nil {
				s.logger.Warn("subscribe failed", "topic", topic, "retry_in", delay, "err", err)
				failed = append(failed, topic)
			}
		}
		if len(failed) > 0 {
			pending = failed
			retry = time.After(delay)
			delay = min(delay*2, time.Minute)
		}
	}
}
