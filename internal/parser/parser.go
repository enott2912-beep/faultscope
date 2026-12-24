package parser

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrMalformedRecord = errors.New("malformed log record")
)

var (
	combinedLogPattern = regexp.MustCompile(
		`^(\S+) \S+ \S+ \[([^\]]+)\] "([^"]*)" ([0-9]{3}) ([0-9]+|-) "([^"]*)" "([^"]*)"$`,
	)
	protocolPattern = regexp.MustCompile(`^HTTP/[0-9]+\.[0-9]+$`)
)

const timestampLayout = "02/Jan/2006:15:04:05 -0700"

type LogRecord struct {
	RemoteAddr   netip.Addr
	Timestamp    time.Time
	Method       string
	Resource     string
	Protocol     string
	Status       int
	ResponseSize int64
}

func ParseLine(line string) (LogRecord, error) {
	matches := combinedLogPattern.FindStringSubmatch(line)
	if matches == nil {
		return LogRecord{}, fmt.Errorf("%w: does not match Combined Log Format", ErrMalformedRecord)
	}

	remoteAddr, err := netip.ParseAddr(matches[1])
	if err != nil {
		return LogRecord{}, fmt.Errorf("%w: invalid remote address %q: %w", ErrMalformedRecord, matches[1], err)
	}

	timestamp, err := time.Parse(timestampLayout, matches[2])
	if err != nil {
		return LogRecord{}, fmt.Errorf("%w: invalid timestamp %q: %w", ErrMalformedRecord, matches[2], err)
	}

	method, resource, protocol, err := parseRequest(matches[3])
	if err != nil {
		return LogRecord{}, err
	}

	status, err := strconv.Atoi(matches[4])
	if err != nil || status < 100 || status > 599 {
		return LogRecord{}, fmt.Errorf("%w: invalid response status %q", ErrMalformedRecord, matches[4])
	}

	var responseSize int64
	if matches[5] != "-" {
		responseSize, err = strconv.ParseInt(matches[5], 10, 64)
		if err != nil || responseSize < 0 {
			return LogRecord{}, fmt.Errorf("%w: invalid response size %q", ErrMalformedRecord, matches[5])
		}
	}

	return LogRecord{
		RemoteAddr:   remoteAddr,
		Timestamp:    timestamp,
		Method:       method,
		Resource:     resource,
		Protocol:     protocol,
		Status:       status,
		ResponseSize: responseSize,
	}, nil
}

func parseRequest(raw string) (method, resource, protocol string, err error) {
	parts := strings.Split(raw, " ")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", fmt.Errorf("%w: invalid request line %q", ErrMalformedRecord, raw)
	}

	if !isToken(parts[0]) {
		return "", "", "", fmt.Errorf("%w: invalid HTTP method %q", ErrMalformedRecord, parts[0])
	}
	if containsControl(parts[1]) {
		return "", "", "", fmt.Errorf("%w: invalid request resource %q", ErrMalformedRecord, parts[1])
	}
	if !protocolPattern.MatchString(parts[2]) {
		return "", "", "", fmt.Errorf("%w: invalid HTTP protocol %q", ErrMalformedRecord, parts[2])
	}

	return parts[0], parts[1], parts[2], nil
}

func isToken(s string) bool {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		isSymbol := strings.ContainsRune("!#$%&'*+-.^_`|~", rune(ch))
		if !isAlpha && !isDigit && !isSymbol {
			return false
		}
	}
	return true
}

func containsControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func Parse(r io.Reader, handle func(LogRecord) error, warn func(line int, err error)) error {
	return ParseContext(context.Background(), r, handle, warn)
}

func ParseContext(ctx context.Context, r io.Reader, handle func(LogRecord) error, warn func(line int, err error)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	reader := bufio.NewReader(r)
	lineNumber := 0

	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("parse log stream: %w", err)
		}

		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("parse log stream: %w", err)
			}
			lineNumber++
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")

			record, parseErr := ParseLine(line)
			if parseErr != nil {
				if warn != nil {
					warn(lineNumber, parseErr)
				}
			} else if handle != nil {
				if err := handle(record); err != nil {
					return fmt.Errorf("handle log record at line %d: %w", lineNumber, err)
				}
			}
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				if err := ctx.Err(); err != nil {
					return fmt.Errorf("parse log stream: %w", err)
				}
				return nil
			}
			return fmt.Errorf("read log stream after line %d: %w", lineNumber, readErr)
		}
	}
}
