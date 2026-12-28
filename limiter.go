package sweetengine

import (
	"fmt"
	"hash/fnv"
	"io"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

// Limiter is a wrapper for input or output plugin which adds rate limiting
type Limiter struct {
	plugin    interface{}
	limit     int
	isPercent bool

	currentRPS  int
	currentTime int64
}

func parseLimitOptions(options string) (limit int, isPercent bool) {
	if n := strings.Index(options, "%"); n > 0 {
		limit, _ = strconv.Atoi(options[:n])
		isPercent = true
	} else {
		limit, _ = strconv.Atoi(options)
		isPercent = false
	}

	return
}

func newLimiterExceptions(l *Limiter) {

	if !l.isPercent {
		return
	}
	speedFactor := float64(l.limit) / float64(100)

	// FileInput、KafkaInput have its own rate limiting. Unlike other inputs we not just dropping requests, we can slow down or speed up request emittion.
	switch input := l.plugin.(type) {
	case *FileInput:
		input.speedFactor = speedFactor
	case *KafkaInput:
		input.speedFactor = speedFactor
	}
}

// NewLimiter constructor for Limiter, accepts plugin and options
// `options` allow to sprcify relatve or absolute limiting
func NewLimiter(plugin interface{}, options string) PluginReadWriter {
	l := new(Limiter)
	l.limit, l.isPercent = parseLimitOptions(options)
	l.plugin = plugin
	l.currentTime = time.Now().UnixNano()

	newLimiterExceptions(l)

	return l
}

func (l *Limiter) isLimitedExceptions() bool {
	if !l.isPercent {
		return false
	}
	// Fileinput、Kafkainput have its own limiting algorithm
	switch l.plugin.(type) {
	case *FileInput:
		return true
	case *KafkaInput:
		return true
	default:
		return false
	}
}

func (l *Limiter) isLimited() bool {
	if l.isLimitedExceptions() {
		return false
	}

	if l.isPercent {
		return l.limit <= rand.Intn(100)
	}

	if (time.Now().UnixNano() - l.currentTime) > time.Second.Nanoseconds() {
		l.currentTime = time.Now().UnixNano()
		l.currentRPS = 0
	}

	if l.currentRPS >= l.limit {
		return true
	}

	l.currentRPS++

	return false
}

// limited reports whether to drop a message. Dropping part of a byte stream
// would corrupt it, so raw payloads are sampled by whole sessions with a
// percentage, and not limited by rate.
func (l *Limiter) limited(msg *Message) bool {
	if msg.Meta[0] == SessionEndPayload {
		return false // not traffic
	}
	if !isRawPayload(msg.Meta) {
		return l.isLimited()
	}
	if !l.isPercent || l.isLimitedExceptions() {
		return false
	}
	hasher := fnv.New32a()
	hasher.Write([]byte(sessionKey(msg)))
	return int(hasher.Sum32()%100) >= l.limit
}

// PluginWrite writes message to this plugin
func (l *Limiter) PluginWrite(msg *Message) (n int, err error) {
	// Close events are not traffic, so they do not count against the limit.
	if l.limited(msg) {
		return 0, nil
	}
	if w, ok := l.plugin.(PluginWriter); ok {
		return w.PluginWrite(msg)
	}
	// avoid further writing
	return 0, io.ErrClosedPipe
}

// PluginRead reads message from this plugin
func (l *Limiter) PluginRead() (msg *Message, err error) {
	if r, ok := l.plugin.(PluginReader); ok {
		msg, err = r.PluginRead()
	} else {
		// avoid further reading
		return nil, io.ErrClosedPipe
	}

	if msg != nil && l.limited(msg) {
		return nil, nil
	}

	return
}

func (l *Limiter) String() string {
	return fmt.Sprintf("Limiting %s to: %d (isPercent: %v)", l.plugin, l.limit, l.isPercent)
}

// Close closes the resources.
func (l *Limiter) Close() error {
	if fi, ok := l.plugin.(io.Closer); ok {
		fi.Close()
	}
	return nil
}
