package pgcopy

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/thesyncim/vibekit/pgproto"
	"github.com/thesyncim/vibekit/pgscan"
)

// Direction identifies whether a COPY statement reads from STDIN or writes to STDOUT.
type Direction uint8

const (
	// FromStdin represents COPY ... FROM STDIN.
	FromStdin Direction = iota
	// ToStdout represents COPY ... TO STDOUT.
	ToStdout
)

// Format selects the PostgreSQL COPY wire encoding.
type Format uint8

const (
	// FormatText selects tab-delimited backslash-escaped text format.
	FormatText Format = iota
	// FormatCSV selects RFC-4180/PostgreSQL CSV format.
	FormatCSV
	// FormatBinary selects PGCOPY binary framing format.
	FormatBinary
)

// Command holds a parsed PostgreSQL COPY statement.
type Command struct {
	Dir          Direction
	Schema       string
	Table        string
	Columns      []string
	Query        string // non-empty for COPY (SELECT ...) TO STDOUT
	Format       Format
	Delimiter    byte
	Quote        byte
	Escape       byte
	NullStr      string
	Header       bool
	ForceNull    []string // column names, or ["*"] for FORCE_NULL *
	ForceNotNull []string // column names, or ["*"] for FORCE_NOT_NULL *
	ForceQuote   []string // column names, or ["*"] for FORCE_QUOTE *
}

func appendASCIIUpper(dst []byte, s string) []byte {
	for i := range len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst
}

func asciiLowerIfUpper(s string) string {
	for i := range len(s) {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := make([]byte, len(s))
			for j := range len(s) {
				c := s[j]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				b[j] = c
			}
			return string(b)
		}
	}
	return s
}

func matchLower(word string, choices ...string) string {
	for _, c := range choices {
		if strings.EqualFold(word, c) {
			return c
		}
	}
	return ""
}

func charPosition(src string, byteOff int) int {
	if byteOff < 0 {
		byteOff = 0
	}
	if byteOff > len(src) {
		byteOff = len(src)
	}
	return utf8.RuneCountInString(src[:byteOff]) + 1
}

// ParseCommand parses PostgreSQL COPY statements:
//
//	COPY [schema.]table [(col1, col2, ...)] FROM STDIN [WITH] [(options...)]
//	COPY [schema.]table [(col1, col2, ...)] TO STDOUT [WITH] [(options...)]
//	COPY (query) TO STDOUT [WITH] [(options...)]
func ParseCommand(src string) (*Command, error) {
	s := pgscan.New(src, nil)
	word := s.Word()
	if !strings.EqualFold(word, "COPY") {
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected COPY")
	}
	cmd := &Command{
		Format:    FormatText,
		Delimiter: '\t',
		Quote:     '"',
		Escape:    '"',
		NullStr:   `\N`,
	}
	delimiterSet := false
	nullSet := false
	escapeSet := false

	s.Skip()
	if s.Pos < len(s.Src) && s.Src[s.Pos] == '(' {
		start := s.Pos + 1
		depth := 0
		for s.Pos < len(s.Src) {
			switch c := s.Src[s.Pos]; c {
			case '\'', '"':
				s.Pos, _ = pgscan.SkipQuotedCancelable(s.Src, s.Pos, c, nil)
				continue
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					cmd.Query = strings.TrimSpace(s.Src[start:s.Pos])
					s.Pos++
					goto afterTarget
				}
			}
			s.Pos++
		}
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "unterminated '(' in COPY query")
	} else {
		tbl, err := parseCopyIdent(&s)
		if err != nil {
			return nil, err
		}
		if s.Symbol('.') {
			if strings.EqualFold(tbl, "pg_temp") {
				cmd.Schema = "pg_temp"
			} else if !strings.EqualFold(tbl, "public") {
				return nil, pgproto.NewError(pgproto.SQLStateInvalidSchemaName,
					fmt.Sprintf("schema %q does not exist", tbl))
			}
			tbl, err = parseCopyIdent(&s)
			if err != nil {
				return nil, err
			}
		}
		cmd.Table = tbl
		s.Skip()
		if s.Pos < len(s.Src) && s.Src[s.Pos] == '(' {
			cols, err := parseCopyParenIdents(&s, "COPY column list")
			if err != nil {
				return nil, err
			}
			cmd.Columns = cols
		}
	}

afterTarget:
	s.Skip()
	if cmd.Query != "" && s.Pos < len(s.Src) && s.Src[s.Pos] == '(' {
		return nil, pgproto.NewErrorAt(pgproto.SQLStateSyntaxError, `syntax error at or near "("`, charPosition(s.Src, s.Pos))
	}
	if cmd.Query != "" && copyQueryHasSelectInto(cmd.Query) {
		return nil, pgproto.NewError(pgproto.SQLStateFeatureNotSupported, "COPY (SELECT INTO) is not supported")
	}
	dirPos := s.Pos
	dirWord := s.Word()
	var expectTarget, dirLabel string
	switch {
	case strings.EqualFold(dirWord, "FROM"):
		if cmd.Query != "" {
			return nil, pgproto.NewErrorAt(pgproto.SQLStateSyntaxError,
				fmt.Sprintf("syntax error at or near %q", asciiLowerIfUpper(dirWord)),
				charPosition(s.Src, dirPos))
		}
		cmd.Dir, expectTarget, dirLabel = FromStdin, "STDIN", "FROM"
	case strings.EqualFold(dirWord, "TO"):
		cmd.Dir, expectTarget, dirLabel = ToStdout, "STDOUT", "TO"
	default:
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected FROM or TO in COPY")
	}
	s.Skip()
	if s.Pos < len(s.Src) && s.Src[s.Pos] == '\'' {
		return nil, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			"COPY "+dirLabel+" file is not supported: use COPY ... "+dirLabel+" "+expectTarget)
	}
	tgtWord := s.Word()
	if strings.EqualFold(tgtWord, "PROGRAM") {
		return nil, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			"COPY "+dirLabel+" PROGRAM is not supported: use COPY ... "+dirLabel+" "+expectTarget)
	}
	if !strings.EqualFold(tgtWord, expectTarget) {
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected "+expectTarget+" after COPY ... "+dirLabel)
	}

	s.Skip()
	if s.Pos < len(s.Src) && s.Src[s.Pos] != ';' {
		if strings.EqualFold(s.PeekWord(), "WITH") {
			_ = s.Word()
			s.Skip()
		}
		if s.Symbol('(') {
			for !s.Symbol(')') {
				if err := parseCopyOption(&s, cmd, &delimiterSet, &nullSet, &escapeSet); err != nil {
					return nil, err
				}
				if s.Symbol(',') {
					continue
				}
				if s.Symbol(')') {
					break
				}
				return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected ',' or ')' in COPY options")
			}
		} else {
			for {
				s.Skip()
				if s.Pos >= len(s.Src) || s.Src[s.Pos] == ';' {
					break
				}
				if err := parseCopyOption(&s, cmd, &delimiterSet, &nullSet, &escapeSet); err != nil {
					return nil, err
				}
			}
		}
	}

	if cmd.Format == FormatCSV {
		if !delimiterSet {
			cmd.Delimiter = ','
		}
		if !nullSet {
			cmd.NullStr = ""
		}
	}
	if !escapeSet {
		cmd.Escape = cmd.Quote
	}
	if cmd.Delimiter == '\n' || cmd.Delimiter == '\r' {
		return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
			"COPY delimiter cannot be newline or carriage return")
	}
	if cmd.Format == FormatText && cmd.Delimiter == '\\' {
		return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
			"COPY delimiter cannot be backslash in text format")
	}
	if strings.ContainsAny(cmd.NullStr, "\r\n") {
		return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
			"COPY null representation cannot use newline or carriage return")
	}
	if strings.IndexByte(cmd.NullStr, cmd.Delimiter) >= 0 {
		return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
			"COPY delimiter cannot appear in the NULL specification")
	}
	if cmd.Format == FormatCSV {
		if cmd.Quote == '\n' || cmd.Quote == '\r' || cmd.Escape == '\n' || cmd.Escape == '\r' {
			which := "escape"
			if cmd.Quote == '\n' || cmd.Quote == '\r' {
				which = "quote"
			}
			return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
				"COPY "+which+" cannot be newline or carriage return")
		}
		if cmd.Delimiter == cmd.Quote || cmd.Delimiter == cmd.Escape {
			which := "escape"
			if cmd.Delimiter == cmd.Quote {
				which = "quote"
			}
			return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
				"COPY delimiter and "+which+" must be different")
		}
	}
	if err := checkCopyForceOption(cmd, len(cmd.ForceNull) > 0 || len(cmd.ForceNotNull) > 0, "FORCE_NULL/FORCE_NOT_NULL", FromStdin, "FROM"); err != nil {
		return nil, err
	}
	if err := checkCopyForceOption(cmd, len(cmd.ForceQuote) > 0, "FORCE_QUOTE", ToStdout, "TO"); err != nil {
		return nil, err
	}
	return cmd, nil
}

func checkCopyForceOption(cmd *Command, present bool, name string, wantDir Direction, dirLabel string) error {
	if !present {
		return nil
	}
	if cmd.Format != FormatCSV {
		return pgproto.NewError(pgproto.SQLStateFeatureNotSupported, "COPY "+name+" is only supported in CSV mode")
	}
	if cmd.Dir != wantDir {
		return pgproto.NewError(pgproto.SQLStateFeatureNotSupported, "COPY "+name+" is only supported in COPY "+dirLabel)
	}
	return nil
}

func copyQueryHasSelectInto(q string) bool {
	s := pgscan.New(q, nil)
	if !strings.EqualFold(s.Word(), "SELECT") {
		return false
	}
	depth := 0
	for {
		s.Skip()
		if s.Pos >= len(s.Src) {
			return false
		}
		switch c := s.Src[s.Pos]; c {
		case '\'', '"':
			s.Pos, _ = pgscan.SkipQuotedCancelable(s.Src, s.Pos, c, nil)
			continue
		case '(':
			depth++
			s.Pos++
			continue
		case ')':
			if depth > 0 {
				depth--
			}
			s.Pos++
			continue
		}
		if depth == 0 {
			if w := s.Word(); w != "" {
				if strings.EqualFold(w, "INTO") {
					return true
				}
				if strings.EqualFold(w, "FROM") || strings.EqualFold(w, "UNION") ||
					strings.EqualFold(w, "INTERSECT") || strings.EqualFold(w, "EXCEPT") {
					return false
				}
				continue
			}
		}
		s.Pos++
	}
}

func parseCopyIdent(s *pgscan.Scanner) (string, error) {
	s.Skip()
	if s.Pos >= len(s.Src) {
		return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "unexpected end of COPY statement")
	}
	if s.Src[s.Pos] == '"' {
		name, ok := s.ReadDoubleQuoted()
		if !ok {
			return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "unterminated quoted identifier in COPY")
		}
		return name, nil
	}
	w := s.Word()
	if w == "" {
		return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "expected identifier in COPY")
	}
	return asciiLowerIfUpper(w), nil
}

func parseCopyStringLit(s *pgscan.Scanner) (string, error) {
	s.Skip()
	if s.Pos >= len(s.Src) {
		return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "expected string literal in COPY option")
	}
	escape := false
	if (s.Src[s.Pos] == 'E' || s.Src[s.Pos] == 'e') && s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '\'' {
		escape = true
		s.Pos++
	}
	if s.Src[s.Pos] != '\'' {
		return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "expected single-quoted string in COPY option")
	}
	s.Pos++
	var stack [128]byte
	buf := stack[:0]
	for s.Pos < len(s.Src) {
		c := s.Src[s.Pos]
		if escape && c == '\\' && s.Pos+1 < len(s.Src) {
			s.Pos++
			switch s.Src[s.Pos] {
			case 't':
				buf = append(buf, '\t')
			case 'n':
				buf = append(buf, '\n')
			case 'r':
				buf = append(buf, '\r')
			case '\\':
				buf = append(buf, '\\')
			case '\'':
				buf = append(buf, '\'')
			default:
				buf = append(buf, s.Src[s.Pos])
			}
			s.Pos++
			continue
		}
		if c == '\'' {
			if s.Pos+1 < len(s.Src) && s.Src[s.Pos+1] == '\'' {
				buf = append(buf, '\'')
				s.Pos += 2
				continue
			}
			s.Pos++
			return string(buf), nil
		}
		buf = append(buf, c)
		s.Pos++
	}
	return "", pgproto.NewError(pgproto.SQLStateSyntaxError, "unterminated string literal in COPY option")
}

func parseCopyOption(s *pgscan.Scanner, cmd *Command, delimiterSet, nullSet, escapeSet *bool) error {
	var buf [32]byte
	opt := appendASCIIUpper(buf[:0], s.Word())
	parseStrOpt := func() (string, error) {
		if strings.EqualFold(s.PeekWord(), "AS") {
			_ = s.Word()
		}
		return parseCopyStringLit(s)
	}
	parseByteOpt := func(name string) (byte, error) {
		val, err := parseStrOpt()
		if err != nil {
			return 0, err
		}
		if len(val) != 1 {
			return 0, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
				fmt.Sprintf("COPY %s must be a single one-byte character", name))
		}
		return val[0], nil
	}
	switch string(opt) {
	case "FORMAT":
		val := appendASCIIUpper(buf[:0], s.Word())
		switch string(val) {
		case "TEXT":
			cmd.Format = FormatText
		case "CSV":
			cmd.Format = FormatCSV
		case "BINARY":
			cmd.Format = FormatBinary
		default:
			return pgproto.NewError(pgproto.SQLStateSyntaxError, fmt.Sprintf("unrecognized COPY format %q", string(val)))
		}
	case "CSV":
		cmd.Format = FormatCSV
	case "BINARY":
		cmd.Format = FormatBinary
	case "DELIMITER":
		b, err := parseByteOpt("delimiter")
		if err != nil {
			return err
		}
		cmd.Delimiter = b
		*delimiterSet = true
	case "NULL":
		val, err := parseStrOpt()
		if err != nil {
			return err
		}
		cmd.NullStr = val
		*nullSet = true
	case "QUOTE":
		b, err := parseByteOpt("quote")
		if err != nil {
			return err
		}
		cmd.Quote = b
	case "ESCAPE":
		b, err := parseByteOpt("escape")
		if err != nil {
			return err
		}
		cmd.Escape = b
		*escapeSet = true
	case "FORCE_NULL", "FORCE_NOT_NULL", "FORCE_QUOTE":
		cols, err := parseCopyColumnList(s)
		if err != nil {
			return err
		}
		switch string(opt) {
		case "FORCE_NULL":
			cmd.ForceNull = append(cmd.ForceNull, cols...)
		case "FORCE_NOT_NULL":
			cmd.ForceNotNull = append(cmd.ForceNotNull, cols...)
		default:
			cmd.ForceQuote = append(cmd.ForceQuote, cols...)
		}
	case "FORCE":
		var dst *[]string
		allowStar := false
		if strings.EqualFold(s.PeekWord(), "NOT") {
			_ = s.Word()
			if !strings.EqualFold(s.Word(), "NULL") {
				return pgproto.NewError(pgproto.SQLStateSyntaxError, "expected NULL after FORCE NOT in COPY")
			}
			dst = &cmd.ForceNotNull
		} else if strings.EqualFold(s.PeekWord(), "QUOTE") {
			_ = s.Word()
			dst = &cmd.ForceQuote
			allowStar = true
		} else {
			return pgproto.NewError(pgproto.SQLStateSyntaxError, "expected NOT NULL or QUOTE after FORCE in COPY")
		}
		s.Skip()
		if allowStar && s.Pos < len(s.Src) && s.Src[s.Pos] == '*' {
			s.Pos++
			*dst = append(*dst, "*")
		} else {
			cols, err := parseCopyIdentList(s, "", false)
			if err != nil {
				return err
			}
			*dst = append(*dst, cols...)
		}
	case "HEADER":
		switch matchLower(s.PeekWord(), "true", "on", "1", "false", "off", "0") {
		case "true", "on", "1":
			_ = s.Word()
			cmd.Header = true
		case "false", "off", "0":
			_ = s.Word()
			cmd.Header = false
		default:
			cmd.Header = true
		}
	case "ENCODING":
		if _, err := parseCopyStringLit(s); err != nil {
			return err
		}
	default:
		return pgproto.NewError(pgproto.SQLStateSyntaxError, fmt.Sprintf("unrecognized COPY option %q", string(opt)))
	}
	return nil
}

func parseCopyParenIdents(s *pgscan.Scanner, what string) ([]string, error) {
	s.Pos++
	return parseCopyIdentList(s, what, true)
}

func parseCopyIdentList(s *pgscan.Scanner, what string, expectRParen bool) ([]string, error) {
	var cols []string
	for {
		col, err := parseCopyIdent(s)
		if err != nil {
			return nil, err
		}
		cols = append(cols, col)
		if s.Symbol(',') {
			continue
		}
		if !expectRParen {
			return cols, nil
		}
		if s.Symbol(')') {
			return cols, nil
		}
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected ',' or ')' in "+what)
	}
}

func parseCopyColumnList(s *pgscan.Scanner) ([]string, error) {
	if s.Symbol('*') {
		return []string{"*"}, nil
	}
	if s.Pos >= len(s.Src) || s.Src[s.Pos] != '(' {
		return nil, pgproto.NewError(pgproto.SQLStateSyntaxError, "expected '(' or '*' in COPY column list option")
	}
	return parseCopyParenIdents(s, "COPY column list option")
}

// ResolveForceFlags maps a FORCE_* column name list (or ["*"]) onto a per-column boolean slice.
func ResolveForceFlags(cols []string, names []string) ([]bool, error) {
	if len(names) == 0 {
		return nil, nil
	}
	flags := make([]bool, len(cols))
	for _, name := range names {
		if name == "*" {
			for i := range flags {
				flags[i] = true
			}
			continue
		}
		matched := false
		for i, col := range cols {
			if strings.EqualFold(col, name) {
				flags[i] = true
				matched = true
				break
			}
		}
		if !matched {
			return nil, pgproto.NewError(pgproto.SQLStateInvalidParameterValue,
				fmt.Sprintf("COPY column %q does not exist in target column list", name))
		}
	}
	return flags, nil
}
