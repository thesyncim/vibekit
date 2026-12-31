// Package pgscan provides a lightweight, zero-cgo, zero-unsafe, cancelable
// PostgreSQL SQL lexical scanner, multi-statement iterator, and $n -> ?
// parameter rewriter.
//
// It tracks PostgreSQL's lexical constructs without a full SQL parser: '--'
// line comments, nested '/* */' block comments, single-quoted strings with ”
// escaping, double-quoted identifiers with "" escaping, and dollar-quoted
// literals ($$...$$ and $tag$...$tag$).
package pgscan

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CancelByteInterval controls how frequently cancelable scan loops invoke
// their cancellation check callback.
const CancelByteInterval = 4 << 10

// MaxParameters matches PostgreSQL's signed int16 Bind parameter ceiling.
const MaxParameters = 32767

var (
	// ErrMixedPlaceholders reports a statement containing both '?' and '$n' placeholders.
	ErrMixedPlaceholders = errors.New("pgscan: statement may use '?' placeholders or $n numbered parameters, not both")
	// ErrInvalidParameter reports an unusable or out-of-range $n parameter number.
	ErrInvalidParameter = errors.New("pgscan: invalid numbered parameter")
)

// CancellationAt invokes check when non-nil and at has reached *next, then
// advances *next by CancelByteInterval.
func CancellationAt(check func() error, at int, next *int) error {
	if check == nil || at < *next {
		return nil
	}
	*next = at + CancelByteInterval
	return check()
}

// IndexByteCancelable returns the index of the first needle byte in src, or -1.
func IndexByteCancelable(src string, needle byte, check func() error) (int, error) {
	if check == nil {
		return strings.IndexByte(src, needle), nil
	}
	next := 0
	for i := 0; i < len(src); i++ {
		if err := CancellationAt(check, i, &next); err != nil {
			return -1, err
		}
		if src[i] == needle {
			return i, nil
		}
	}
	return -1, nil
}

// IndexStringCancelable returns the index of the first occurrence of needle in src, or -1.
func IndexStringCancelable(src, needle string, check func() error) (int, error) {
	if check == nil {
		return strings.Index(src, needle), nil
	}
	if needle == "" {
		if err := check(); err != nil {
			return -1, err
		}
		return 0, nil
	}
	for start := 0; start+len(needle) <= len(src); start += CancelByteInterval {
		if err := check(); err != nil {
			return -1, err
		}
		end := min(len(src), start+CancelByteInterval+len(needle)-1)
		if idx := strings.Index(src[start:end], needle); idx >= 0 {
			return start + idx, nil
		}
	}
	return -1, nil
}

// SkipLineCommentCancelable advances past a '--' comment starting at start.
func SkipLineCommentCancelable(src string, start int, check func() error) (int, error) {
	n, err := IndexByteCancelable(src[start:], '\n', check)
	if err != nil || n < 0 {
		return len(src), err
	}
	return start + n + 1, nil
}

// SkipBlockCommentCancelable advances past a (possibly nested) '/* ... */'
// block comment starting at start. It returns (end, closed, err).
func SkipBlockCommentCancelable(src string, start int, check func() error) (int, bool, error) {
	depth := 1
	i := start + 2
	next := 0
	for i+1 < len(src) {
		if err := CancellationAt(check, i, &next); err != nil {
			return 0, false, err
		}
		c := src[i]
		if c == '/' && src[i+1] == '*' {
			depth++
			i += 2
			continue
		}
		if c == '*' && src[i+1] == '/' {
			depth--
			i += 2
			if depth == 0 {
				return i, true, nil
			}
			continue
		}
		i++
	}
	return len(src), false, nil
}

// SkipQuotedCheckedCancelable advances past a quoted literal or identifier
// starting at i where quote is escaped by doubling. Returns (end, closed, err).
func SkipQuotedCheckedCancelable(src string, i int, quote byte, check func() error) (int, bool, error) {
	start := i
	i++
	next := 0
	for i < len(src) {
		if check != nil {
			if err := CancellationAt(check, i-start, &next); err != nil {
				return 0, false, err
			}
		}
		if src[i] != quote {
			i++
			continue
		}
		if i+1 < len(src) && src[i+1] == quote {
			i += 2
			continue
		}
		return i + 1, true, nil
	}
	return len(src), false, nil
}

// SkipQuotedCancelable advances past a quoted literal or identifier starting at i.
func SkipQuotedCancelable(src string, i int, quote byte, check func() error) (int, error) {
	end, _, err := SkipQuotedCheckedCancelable(src, i, quote, check)
	return end, err
}

// SkipDollarQuotedCancelable skips a PostgreSQL dollar-quoted string literal
// ($$...$$ or $tag$...$tag$) starting at src[start] == '$'. When src[start:]
// does not open a valid dollar-quote tag (such as $1), it returns (start, false, nil).
func SkipDollarQuotedCancelable(src string, start int, check func() error) (int, bool, error) {
	if start >= len(src) || src[start] != '$' {
		return start, false, nil
	}
	j := start + 1
	if j >= len(src) {
		return start, false, nil
	}
	if src[j] != '$' {
		c := src[j]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c >= 0x80) {
			return start, false, nil
		}
		j++
		for j < len(src) {
			c = src[j]
			if c == '$' {
				break
			}
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c >= 0x80) {
				return start, false, nil
			}
			j++
		}
		if j >= len(src) || src[j] != '$' {
			return start, false, nil
		}
	}
	tag := src[start : j+1]
	n, err := IndexStringCancelable(src[j+1:], tag, check)
	if err != nil {
		return start, true, err
	}
	if n < 0 {
		return len(src), true, nil
	}
	return j + 1 + n + len(tag), true, nil
}

// SkipSQLNonCodeCancelable skips one quoted literal, dollar-quoted literal, or
// comment starting at src[i].
func SkipSQLNonCodeCancelable(src string, i int, check func() error) (int, bool, error) {
	switch src[i] {
	case '\'', '"':
		end, err := SkipQuotedCancelable(src, i, src[i], check)
		return end, true, err
	case '$':
		return SkipDollarQuotedCancelable(src, i, check)
	case '-':
		if i+1 < len(src) && src[i+1] == '-' {
			end, err := SkipLineCommentCancelable(src, i, check)
			return end, true, err
		}
	case '/':
		if i+1 < len(src) && src[i+1] == '*' {
			end, _, err := SkipBlockCommentCancelable(src, i, check)
			return end, true, err
		}
	}
	return i, false, nil
}

// TrimSpaceCancelable behaves like strings.TrimSpace with periodic cancellation checks.
func TrimSpaceCancelable(src string, check func() error) (string, error) {
	if check == nil {
		return strings.TrimSpace(src), nil
	}
	next := 0
	start := 0
	for start < len(src) {
		if err := CancellationAt(check, start, &next); err != nil {
			return "", err
		}
		r, size := utf8.DecodeRuneInString(src[start:])
		if !unicode.IsSpace(r) {
			break
		}
		start += size
	}
	next = 0
	end := len(src)
	for end > start {
		if err := CancellationAt(check, len(src)-end, &next); err != nil {
			return "", err
		}
		r, size := utf8.DecodeLastRuneInString(src[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= size
	}
	return src[start:end], nil
}

// ValidUTF8Cancelable validates UTF-8 in src with periodic cancellation checks.
func ValidUTF8Cancelable(src string, check func() error) (bool, error) {
	if check == nil {
		return utf8.ValidString(src), nil
	}
	for start := 0; start < len(src); {
		if err := check(); err != nil {
			return false, err
		}
		end := min(len(src), start+CancelByteInterval)
		if end < len(src) && !utf8.RuneStart(src[end]) {
			boundary := end
			for boundary > start && end-boundary < utf8.UTFMax && !utf8.RuneStart(src[boundary]) {
				boundary--
			}
			if utf8.RuneStart(src[boundary]) {
				end = boundary
			}
		}
		if end == start || !utf8.ValidString(src[start:end]) {
			return false, nil
		}
		start = end
	}
	return true, nil
}

// AppendStringCancelable appends src to dst in CancelByteInterval chunks,
// invoking check between chunks when non-nil.
func AppendStringCancelable(dst []byte, src string, check func() error) ([]byte, error) {
	if check == nil {
		return append(dst, src...), nil
	}
	for len(src) > 0 {
		if err := check(); err != nil {
			return dst, err
		}
		chunk := min(len(src), CancelByteInterval)
		dst = append(dst, src[:chunk]...)
		src = src[chunk:]
	}
	return dst, nil
}

// IsWordByte reports whether c is an ASCII SQL bare-identifier byte.
func IsWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// Scanner walks SQL text past whitespace and comments without a full parser.
type Scanner struct {
	Src       string
	Pos       int
	Malformed bool
	check     func() error
	nextCheck int
	CancelErr error
}

// New creates a Scanner over src with optional cancellation callback check.
func New(src string, check func() error) Scanner {
	return Scanner{Src: src, check: check}
}

func (s *Scanner) canceledAt(at int) bool {
	if s.CancelErr != nil {
		return true
	}
	if err := CancellationAt(s.check, at, &s.nextCheck); err != nil {
		s.CancelErr = err
		return true
	}
	return false
}

// Skip advances past ASCII whitespace, '--' comments, and '/* ... */' comments.
func (s *Scanner) Skip() {
	for s.Pos < len(s.Src) {
		if s.canceledAt(s.Pos) {
			return
		}
		c := s.Src[s.Pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			s.Pos++
		case c == '-' && s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '-':
			end, err := SkipLineCommentCancelable(s.Src, s.Pos, s.check)
			if err != nil {
				s.CancelErr = err
				return
			}
			s.Pos = end
		case c == '/' && s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '*':
			end, ok, err := SkipBlockCommentCancelable(s.Src, s.Pos, s.check)
			if err != nil {
				s.CancelErr = err
				return
			}
			s.Pos = end
			if !ok {
				s.Malformed = true
			}
		default:
			return
		}
	}
}

// Word returns the next bare identifier or keyword, or "" if none is present.
func (s *Scanner) Word() string {
	s.Skip()
	if s.CancelErr != nil {
		return ""
	}
	start := s.Pos
	for s.Pos < len(s.Src) && IsWordByte(s.Src[s.Pos]) {
		if s.canceledAt(s.Pos) {
			return ""
		}
		s.Pos++
	}
	return s.Src[start:s.Pos]
}

// ParameterName reads a PostgreSQL var_name (one or more bare or double-quoted
// identifiers joined by '.'). Returns "" if malformed.
func (s *Scanner) ParameterName() string {
	s.Skip()
	if s.CancelErr != nil {
		return ""
	}
	first, ok := s.parameterNamePart()
	if !ok {
		return ""
	}
	if s.Pos >= len(s.Src) || s.Src[s.Pos] != '.' {
		return first
	}
	var stack [128]byte
	name := append(stack[:0], first...)
	for s.Pos < len(s.Src) && s.Src[s.Pos] == '.' {
		s.Pos++
		part, ok := s.parameterNamePart()
		if !ok {
			return ""
		}
		name = append(name, '.')
		name = append(name, part...)
	}
	return string(name)
}

// ReadQuoted decodes a quoted literal or identifier starting at s.Pos with
// doubled-quote escaping.
func (s *Scanner) ReadQuoted(quote byte) (string, bool) {
	var stack [128]byte
	out := stack[:0]
	for i := s.Pos + 1; i < len(s.Src); i++ {
		if s.canceledAt(i) {
			return "", false
		}
		if s.Src[i] != quote {
			out = append(out, s.Src[i])
			continue
		}
		if i+1 < len(s.Src) && s.Src[i+1] == quote {
			out = append(out, quote)
			i++
			continue
		}
		s.Pos = i + 1
		return string(out), true
	}
	return "", false
}

// ReadDoubleQuoted decodes a double-quoted identifier at s.Pos with "" escaping.
func (s *Scanner) ReadDoubleQuoted() (string, bool) {
	return s.ReadQuoted('"')
}

func (s *Scanner) parameterNamePart() (string, bool) {
	if s.Pos < len(s.Src) && s.Src[s.Pos] == '"' {
		name, ok := s.ReadDoubleQuoted()
		return name, ok && len(name) > 0
	}
	start := s.Pos
	for s.Pos < len(s.Src) && IsWordByte(s.Src[s.Pos]) {
		if s.canceledAt(s.Pos) {
			return "", false
		}
		s.Pos++
	}
	return s.Src[start:s.Pos], s.Pos > start
}

// PeekWord returns the next bare word without advancing s.Pos.
func (s *Scanner) PeekWord() string {
	save := s.Pos
	saveNext := s.nextCheck
	w := s.Word()
	s.Pos = save
	if s.CancelErr == nil {
		s.nextCheck = saveNext
	}
	return w
}

// Symbol consumes c if it is the next non-space/comment byte.
func (s *Scanner) Symbol(c byte) bool {
	s.Skip()
	if s.CancelErr != nil {
		return false
	}
	if s.Pos < len(s.Src) && s.Src[s.Pos] == c {
		s.Pos++
		return true
	}
	return false
}

// AtEnd reports whether only whitespace, comments, and an optional trailing ';' remain.
func (s *Scanner) AtEnd() bool {
	s.Skip()
	if s.Malformed || s.CancelErr != nil {
		return false
	}
	if s.Pos < len(s.Src) && s.Src[s.Pos] == ';' {
		s.Pos++
		s.Skip()
	}
	return !s.Malformed && s.Pos >= len(s.Src)
}

// Rest returns the remaining text with surrounding space, trailing comments,
// and a single optional statement terminator removed.
func (s *Scanner) Rest() (string, bool) {
	s.Skip()
	if s.Malformed || s.CancelErr != nil {
		return "", false
	}
	start := s.Pos
	semanticEnd := start
	for s.Pos < len(s.Src) {
		if s.canceledAt(s.Pos) {
			return "", false
		}
		switch c := s.Src[s.Pos]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			s.Pos++
		case c == '\'' || c == '"':
			end, ok, err := SkipQuotedCheckedCancelable(s.Src, s.Pos, c, s.check)
			if err != nil {
				s.CancelErr = err
				return "", false
			}
			if !ok {
				s.Pos = len(s.Src)
				return "", false
			}
			s.Pos = end
			semanticEnd = end
		case c == '-' && s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '-':
			end, err := SkipLineCommentCancelable(s.Src, s.Pos, s.check)
			if err != nil {
				s.CancelErr = err
				return "", false
			}
			s.Pos = end
		case c == '/' && s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '*':
			end, ok, err := SkipBlockCommentCancelable(s.Src, s.Pos, s.check)
			if err != nil {
				s.CancelErr = err
				return "", false
			}
			s.Pos = end
			if !ok {
				s.Malformed = true
				return "", false
			}
		case c == ';':
			s.Pos++
			s.Skip()
			if s.Malformed || s.Pos != len(s.Src) {
				return "", false
			}
		default:
			s.Pos++
			semanticEnd = s.Pos
		}
	}
	text, err := TrimSpaceCancelable(s.Src[start:semanticEnd], s.check)
	if err != nil {
		s.CancelErr = err
		return "", false
	}
	s.Pos = len(s.Src)
	return text, true
}

// Quoted reads a single-quoted string literal, returning its decoded value.
func (s *Scanner) Quoted() (string, bool) {
	s.Skip()
	if s.CancelErr != nil || s.Pos >= len(s.Src) || s.Src[s.Pos] != '\'' {
		return "", false
	}
	return s.ReadQuoted('\'')
}

// Number reads an unsigned decimal integer token.
func (s *Scanner) Number() (string, bool) {
	s.Skip()
	if s.CancelErr != nil {
		return "", false
	}
	start := s.Pos
	for s.Pos < len(s.Src) && s.Src[s.Pos] >= '0' && s.Src[s.Pos] <= '9' {
		if s.canceledAt(s.Pos) {
			return "", false
		}
		s.Pos++
	}
	if s.Pos == start {
		return "", false
	}
	return s.Src[start:s.Pos], true
}

// StatementIterator walks a simple-query SQL string one statement at a time
// without allocating a []string slice.
type StatementIterator struct {
	src       string
	pos       int
	done      bool
	saw       bool
	sentEmpty bool
	check     func() error
	nextCheck int
}

// NewStatementIterator creates a StatementIterator over src.
func NewStatementIterator(src string, check func() error) StatementIterator {
	return StatementIterator{src: src, check: check}
}

// Next returns the next non-empty statement (or a single empty statement when
// the entire input is empty/comments/semicolons).
func (s *StatementIterator) Next() (string, bool, error) {
	for !s.done {
		start := s.pos
		i := start
		for i < len(s.src) {
			if err := CancellationAt(s.check, i, &s.nextCheck); err != nil {
				return "", false, err
			}
			if next, skipped, err := SkipSQLNonCodeCancelable(s.src, i, s.check); err != nil {
				return "", false, err
			} else if skipped {
				i = next
				continue
			}
			if s.src[i] != ';' {
				i++
				continue
			}
			text := s.src[start:i]
			s.pos = i + 1
			trimmed, err := TrimSpaceCancelable(text, s.check)
			if err != nil {
				return "", false, err
			}
			if trimmed != "" {
				s.saw = true
				return text, true, nil
			}
			i = s.pos
			start = i
		}
		s.done = true
		s.pos = len(s.src)
		text := s.src[start:]
		trimmed, err := TrimSpaceCancelable(text, s.check)
		if err != nil {
			return "", false, err
		}
		if trimmed != "" {
			s.saw = true
			return text, true, nil
		}
	}
	if !s.saw && !s.sentEmpty {
		s.sentEmpty = true
		return "", true, nil
	}
	return "", false, nil
}

// RewriteNumberedParameters replaces PostgreSQL $n placeholders with '?' while
// preserving byte offsets (padding with spaces), returning the rewritten SQL,
// the 1-based parameter permutation order, and the highest parameter index.
//
// When src contains no $n placeholders, it is returned unchanged with a nil order.
func RewriteNumberedParameters(src string, check func() error) (string, []int, int, error) {
	hasDollar := false
	if check == nil {
		hasDollar = strings.IndexByte(src, '$') >= 0
	} else {
		idx, err := IndexByteCancelable(src, '$', check)
		if err != nil {
			return "", nil, 0, err
		}
		hasDollar = idx >= 0
	}
	if !hasDollar {
		return src, nil, 0, nil
	}
	var (
		order       []int
		highest     int
		sawQuestion bool
		out         []byte
		copied      int
		nextCheck   int
	)
	for i := 0; i < len(src); {
		if err := CancellationAt(check, i, &nextCheck); err != nil {
			return "", nil, 0, err
		}
		if next, skipped, err := SkipSQLNonCodeCancelable(src, i, check); err != nil {
			return "", nil, 0, err
		} else if skipped {
			i = next
			continue
		}
		switch src[i] {
		case '?':
			sawQuestion = true
			i++
		case '$':
			start := i
			if start > 0 && (IsWordByte(src[start-1]) || src[start-1] == '$' || src[start-1] >= 0x80) {
				i++
				continue
			}
			i++
			var digitCheck int
			for i < len(src) && src[i] >= '0' && src[i] <= '9' {
				if err := CancellationAt(check, i-start, &digitCheck); err != nil {
					return "", nil, 0, err
				}
				i++
			}
			digits := src[start+1 : i]
			if digits == "" {
				continue
			}
			n, err := strconv.Atoi(digits)
			if err != nil || n < 1 || n > MaxParameters {
				return "", nil, 0, ErrInvalidParameter
			}
			if out == nil {
				out = make([]byte, 0, len(src))
			}
			var appendErr error
			out, appendErr = AppendStringCancelable(out, src[copied:start], check)
			if appendErr != nil {
				return "", nil, 0, appendErr
			}
			order = append(order, n)
			if n > highest {
				highest = n
			}
			out = append(out, '?')
			for range i - start - 1 {
				out = append(out, ' ')
			}
			copied = i
		default:
			i++
		}
	}
	if order == nil {
		return src, nil, 0, nil
	}
	if sawQuestion {
		return "", nil, 0, ErrMixedPlaceholders
	}
	var appendErr error
	out, appendErr = AppendStringCancelable(out, src[copied:], check)
	if appendErr != nil {
		return "", nil, 0, appendErr
	}
	return string(out), order, highest, nil
}
