// Package pgscram implements PostgreSQL SCRAM-SHA-256 authentication
// (RFC 5802 / RFC 7677) with RFC 4013 SASLprep normalization via
// github.com/thesyncim/vibekit/saslprep and constant-time mock verification
// to prevent user-enumeration timing oracles.
package pgscram

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/thesyncim/vibekit/pgproto"
	"github.com/thesyncim/vibekit/saslprep"
)

const (
	// Mechanism is the SASL mechanism name advertised to PostgreSQL clients.
	Mechanism = "SCRAM-SHA-256"

	// DefaultIterations is the minimum and default PBKDF2 iteration count (RFC 7677).
	DefaultIterations = 4096
	// SaltLength is the minimum verifier salt size in bytes (RFC 7677).
	SaltLength = 16
	// NonceLength is the raw random server nonce size in bytes before base64 encoding.
	NonceLength = 18
)

// Verifier holds one user's stored SCRAM-SHA-256 credentials: salt, PBKDF2
// iteration count, StoredKey, and ServerKey. It never retains the password.
type Verifier struct {
	salt       []byte
	iterations int
	storedKey  []byte
	serverKey  []byte
}

// Valid reports whether v holds a complete, usable SCRAM-SHA-256 verifier.
func (v Verifier) Valid() bool {
	return len(v.salt) >= SaltLength &&
		v.iterations >= DefaultIterations &&
		len(v.storedKey) == sha256.Size &&
		len(v.serverKey) == sha256.Size
}

// Salt returns a copy of the verifier salt.
func (v Verifier) Salt() []byte {
	return append([]byte(nil), v.salt...)
}

// Iterations returns the PBKDF2 iteration count.
func (v Verifier) Iterations() int {
	return v.iterations
}

// NewVerifier derives a verifier from a cleartext password with a fresh random
// salt after applying RFC 4013 SASLprep normalization.
func NewVerifier(password string) (Verifier, error) {
	normalized, err := saslprep.Normalize(password)
	if err != nil {
		return Verifier{}, fmt.Errorf("pgscram: invalid SCRAM password: %w", err)
	}
	if normalized == "" {
		return Verifier{}, errors.New("pgscram: SCRAM password may not be empty")
	}
	salt := make([]byte, SaltLength)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return Verifier{}, err
	}
	return DeriveVerifier(normalized, salt, DefaultIterations)
}

// DeriveVerifier derives a Verifier from a SASLprep-normalized password, salt,
// and PBKDF2 iteration count.
func DeriveVerifier(password string, salt []byte, iterations int) (Verifier, error) {
	if len(salt) < SaltLength {
		return Verifier{}, fmt.Errorf("pgscram: salt must be at least %d bytes", SaltLength)
	}
	if iterations < DefaultIterations {
		return Verifier{}, fmt.Errorf("pgscram: iterations must be at least %d", DefaultIterations)
	}
	salted, err := pbkdf2.Key(sha256.New, password, salt, iterations, sha256.Size)
	if err != nil {
		return Verifier{}, err
	}
	clientKey := macArray(salted, "Client Key")
	stored := sha256.Sum256(clientKey[:])
	serverKey := macArray(salted, "Server Key")
	srvSlice := make([]byte, sha256.Size)
	copy(srvSlice, serverKey[:])
	storedSlice := make([]byte, sha256.Size)
	copy(storedSlice, stored[:])
	saltCopy := make([]byte, len(salt))
	copy(saltCopy, salt)
	return Verifier{
		salt:       saltCopy,
		iterations: iterations,
		storedKey:  storedSlice,
		serverKey:  srvSlice,
	}, nil
}

// Server holds a verifier lookup callback and a per-server secret used to
// fabricate stable mock verifiers for unknown users (and perform equivalent
// PBKDF2 work on every attempt to avoid user-enumeration timing leaks).
type Server struct {
	lookup     func(user string) (Verifier, bool, error)
	mockSecret []byte
}

// NewServer constructs a SCRAM-SHA-256 server authenticator backed by lookup.
func NewServer(lookup func(user string) (Verifier, bool, error)) (*Server, error) {
	if lookup == nil {
		return nil, errors.New("pgscram: SCRAM requires a non-nil verifier lookup")
	}
	secret := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return nil, fmt.Errorf("pgscram: cannot initialize mock-authentication secret: %w", err)
	}
	return &Server{lookup: lookup, mockSecret: secret}, nil
}

// Validate checks that s was initialized safely via NewServer.
func (s *Server) Validate() error {
	if s == nil || s.lookup == nil {
		return errors.New("pgscram: SCRAM requires a non-nil verifier lookup")
	}
	if len(s.mockSecret) != 32 {
		return errors.New("pgscram: mock-authentication secret is not initialized")
	}
	return nil
}

func (s *Server) mockVerifier(user string) (Verifier, error) {
	saltMac := macParts(s.mockSecret, "salt:", user, "", "", "")
	pwMac := macParts(s.mockSecret, "password:", user, "", "", "")
	return DeriveVerifier(string(pwMac[:]), saltMac[:SaltLength], DefaultIterations)
}

// Exchange drives a single SCRAM-SHA-256 authentication handshake for one user.
// Callers invoke HandleClientFirst (passing the raw PGv3 SASLInitialResponse
// payload) followed by HandleClientFinal (passing the raw SASLResponse payload).
type Exchange struct {
	user        string
	verifier    Verifier
	known       bool
	first       clientFirst
	combined    string
	serverFirst string
	state       uint8
}

const (
	stateInit uint8 = iota
	stateAwaitingFinal
	stateDone
)

// Start looks up user's verifier and derives the per-user mock verifier
// unconditionally so known and unknown users take equivalent PBKDF2 work.
func (s *Server) Start(user string) (*Exchange, error) {
	if err := s.Validate(); err != nil {
		return nil, pgproto.NewError(pgproto.SQLStateInternalError, err.Error())
	}
	mock, err := s.mockVerifier(user)
	if err != nil {
		return nil, pgproto.NewError(pgproto.SQLStateInternalError, "pgscram: cannot derive mock verifier: "+err.Error())
	}
	verifier, known, err := s.lookup(user)
	if err != nil {
		return nil, pgproto.NewError(pgproto.SQLStateOr(err, pgproto.SQLStateCannotConnectNow), err.Error())
	}
	if !known || !verifier.Valid() {
		verifier = mock
		known = false
	}
	return &Exchange{
		user:     user,
		verifier: verifier,
		known:    known,
		state:    stateInit,
	}, nil
}

// HandleClientFirst decodes a PGv3 SASLInitialResponse payload and returns the
// server-first-message bytes for AuthenticationSASLContinue.
func (e *Exchange) HandleClientFirst(saslInitialBody []byte) ([]byte, error) {
	if e.state != stateInit {
		return nil, pgproto.NewError(pgproto.SQLStateProtocolViolation, "unexpected SCRAM client-first message")
	}
	first, err := ParseSASLInitial(saslInitialBody)
	if err != nil {
		return nil, err
	}
	serverNonce, err := newNonce()
	if err != nil {
		return nil, pgproto.NewError(pgproto.SQLStateInternalError, "pgscram: failed to generate server nonce: "+err.Error())
	}
	combined := first.gs2Nonce() + serverNonce
	var buf [256]byte
	sf := append(buf[:0], "r="...)
	sf = append(sf, combined...)
	sf = append(sf, ",s="...)
	encLen := base64.StdEncoding.EncodedLen(len(e.verifier.salt))
	sfLen := len(sf)
	if sfLen+encLen+16 <= cap(sf) {
		sf = sf[:sfLen+encLen]
		base64.StdEncoding.Encode(sf[sfLen:], e.verifier.salt)
	} else {
		sf = base64.StdEncoding.AppendEncode(sf, e.verifier.salt)
	}
	sf = append(sf, ",i="...)
	sf = strconv.AppendInt(sf, int64(e.verifier.iterations), 10)

	out := make([]byte, len(sf))
	copy(out, sf)
	e.first = first
	e.combined = combined
	e.serverFirst = string(out)
	e.state = stateAwaitingFinal
	return out, nil
}

// HandleClientFinal verifies the client-final-message proof in constant time
// and returns the server-final-message ("v=<b64sig>") for AuthenticationSASLFinal.
func (e *Exchange) HandleClientFinal(clientFinalBody []byte) ([]byte, error) {
	if e.state != stateAwaitingFinal {
		return nil, pgproto.NewError(pgproto.SQLStateProtocolViolation, "unexpected SCRAM client-final message")
	}
	e.state = stateDone
	proof, withoutProof, err := parseClientFinal(string(clientFinalBody), e.combined, e.first.gs2Header)
	if err != nil {
		return nil, err
	}
	clientSignature := macParts(e.verifier.storedKey, e.first.bare, ",", e.serverFirst, ",", withoutProof)
	if len(proof) != len(clientSignature) {
		return nil, errAuthFailed(e.user)
	}
	var clientKey [sha256.Size]byte
	for i := range proof {
		clientKey[i] = proof[i] ^ clientSignature[i]
	}
	candidate := sha256.Sum256(clientKey[:])
	if subtle.ConstantTimeCompare(candidate[:], e.verifier.storedKey) != 1 || !e.known {
		return nil, errAuthFailed(e.user)
	}
	serverSignature := macParts(e.verifier.serverKey, e.first.bare, ",", e.serverFirst, ",", withoutProof)
	sigMsg := make([]byte, 2+44)
	sigMsg[0], sigMsg[1] = 'v', '='
	base64.StdEncoding.Encode(sigMsg[2:], serverSignature[:])
	return sigMsg, nil
}

// ClientFirst represents a parsed RFC 5802 SCRAM client-first message.
type clientFirst struct {
	gs2Header string
	bare      string
	nonce     string
}

func (c clientFirst) gs2Nonce() string { return c.nonce }

// ParseSASLInitial decodes a PGv3 SASLInitialResponse payload (mechanism CString,
// int32 length, mechanism-specific client-first bytes).
func ParseSASLInitial(body []byte) (clientFirst, error) {
	f := pgproto.NewFields(body)
	mechanism := f.CString()
	size := f.Int32()
	data := f.Slice(int(size))
	if err := f.End(); err != nil {
		return clientFirst{}, pgproto.NewError(pgproto.SQLStateProtocolViolation, err.Error())
	}
	if mechanism != Mechanism {
		if mechanism == "SCRAM-SHA-256-PLUS" {
			return clientFirst{}, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
				"SCRAM-SHA-256-PLUS channel binding is not implemented; this server offers SCRAM-SHA-256")
		}
		return clientFirst{}, pgproto.NewError(pgproto.SQLStateInvalidAuthorization,
			fmt.Sprintf("unsupported SASL mechanism %q; this server offers SCRAM-SHA-256", mechanism))
	}
	return parseClientFirst(string(data))
}

func parseClientFirst(msg string) (clientFirst, error) {
	flag, rest, ok := strings.Cut(msg, ",")
	if !ok {
		return clientFirst{}, malformedSCRAM()
	}
	authzid, bare, ok := strings.Cut(rest, ",")
	if !ok {
		return clientFirst{}, malformedSCRAM()
	}
	switch {
	case flag == "n" || flag == "y":
	case strings.HasPrefix(flag, "p="):
		return clientFirst{}, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			"the client requires SCRAM channel binding over TLS, which this server has not implemented")
	default:
		return clientFirst{}, malformedSCRAM()
	}
	if authzid != "" {
		if !strings.HasPrefix(authzid, "a=") || !validSCRAMName(authzid[2:], false) {
			return clientFirst{}, malformedSCRAM()
		}
		return clientFirst{}, pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			"SCRAM authorization identities are not supported")
	}
	first := clientFirst{gs2Header: flag + "," + authzid + ",", bare: bare}

	attrs := scramAttributeScanner{text: bare}
	name, username, err := attrs.nextAttr()
	if err != nil {
		return clientFirst{}, err
	}
	if name != 'n' || !validSCRAMName(username, true) {
		return clientFirst{}, malformedSCRAM()
	}
	name, nonce, err := attrs.nextAttr()
	if err != nil {
		return clientFirst{}, err
	}
	if name != 'r' || !validSCRAMNonce(nonce) {
		return clientFirst{}, malformedSCRAM()
	}
	first.nonce = nonce
	for {
		var value string
		name, value, err = attrs.nextAttr()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return clientFirst{}, err
		}
		if isDefinedSCRAMAttribute(name) || value == "" {
			return clientFirst{}, malformedSCRAM()
		}
	}
	return first, nil
}

func parseClientFinal(msg, expectedNonce, gs2Header string) (proof []byte, withoutProof string, err error) {
	withoutProof, encodedProof, ok := strings.CutLast(msg, ",p=")
	if !ok || encodedProof == "" {
		return nil, "", malformedSCRAM()
	}

	attrs := scramAttributeScanner{text: withoutProof}
	name, binding, scanErr := attrs.nextAttr()
	if scanErr != nil {
		return nil, "", scanErr
	}
	if name != 'c' || binding == "" {
		return nil, "", malformedSCRAM()
	}
	wantBinding := base64.StdEncoding.EncodeToString([]byte(gs2Header))
	if binding != wantBinding {
		return nil, "", pgproto.NewError(pgproto.SQLStateInvalidAuthorization,
			"the SCRAM channel-binding header echoed by the client does not match its initial header")
	}

	name, nonce, scanErr := attrs.nextAttr()
	if scanErr != nil {
		return nil, "", scanErr
	}
	if name != 'r' || !validSCRAMNonce(nonce) {
		return nil, "", malformedSCRAM()
	}
	if subtle.ConstantTimeCompare([]byte(nonce), []byte(expectedNonce)) != 1 {
		return nil, "", pgproto.NewError(pgproto.SQLStateInvalidAuthorization,
			"the SCRAM nonce returned by the client does not match the server-issued nonce")
	}

	for {
		var value string
		name, value, scanErr = attrs.nextAttr()
		if errors.Is(scanErr, io.EOF) {
			break
		}
		if scanErr != nil {
			return nil, "", scanErr
		}
		if isDefinedSCRAMAttribute(name) || value == "" {
			return nil, "", malformedSCRAM()
		}
	}

	proof, decodeErr := base64.StdEncoding.Strict().DecodeString(encodedProof)
	if decodeErr != nil || len(proof) == 0 {
		return nil, "", malformedSCRAM()
	}
	return proof, withoutProof, nil
}

type scramAttributeScanner struct {
	text string
	pos  int
	seen [256]bool
}

func (s *scramAttributeScanner) next() (name byte, value string, err error) {
	if s.pos == len(s.text) {
		return 0, "", io.EOF
	}
	start := s.pos
	end := len(s.text)
	if comma := strings.IndexByte(s.text[start:], ','); comma >= 0 {
		end = start + comma
		s.pos = end + 1
		if s.pos == len(s.text) {
			return 0, "", malformedSCRAM()
		}
	} else {
		s.pos = len(s.text)
	}
	attr := s.text[start:end]
	if len(attr) < 2 || attr[1] != '=' || !isSCRAMAttributeName(attr[0]) ||
		!utf8.ValidString(attr) || strings.IndexByte(attr[2:], 0) >= 0 {
		return 0, "", malformedSCRAM()
	}
	name = attr[0]
	if s.seen[name] {
		return name, "", malformedSCRAM()
	}
	s.seen[name] = true
	return name, attr[2:], nil
}

func (s *scramAttributeScanner) nextAttr() (byte, string, error) {
	name, value, err := s.next()
	if name == 'm' {
		return name, "", pgproto.NewError(pgproto.SQLStateFeatureNotSupported,
			"SCRAM mandatory extensions are not supported")
	}
	return name, value, err
}

func isSCRAMAttributeName(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isDefinedSCRAMAttribute(c byte) bool {
	switch c {
	case 'a', 'c', 'e', 'i', 'm', 'n', 'p', 'r', 's', 'v':
		return true
	}
	return false
}

func validSCRAMNonce(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] < 0x21 || value[i] > 0x7e || value[i] == ',' {
			return false
		}
	}
	return true
}

func validSCRAMName(value string, emptyOK bool) bool {
	if value == "" {
		return emptyOK
	}
	for i := 0; i < len(value); i++ {
		if value[i] != '=' {
			continue
		}
		if i+2 >= len(value) || value[i+1:i+3] != "2C" && value[i+1:i+3] != "3D" {
			return false
		}
		i += 2
	}
	return true
}

func newNonce() (string, error) {
	var b [NonceLength]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b[:]), nil
}

func macArray(key []byte, text string) [sha256.Size]byte {
	return macParts(key, text, "", "", "", "")
}

func macParts(key []byte, p1, p2, p3, p4, p5 string) [sha256.Size]byte {
	const blockSize = sha256.BlockSize
	var k [blockSize]byte
	if len(key) > blockSize {
		sum := sha256.Sum256(key)
		copy(k[:], sum[:])
	} else {
		copy(k[:], key)
	}
	var ipad, opad [blockSize]byte
	for i := range blockSize {
		ipad[i] = k[i] ^ 0x36
		opad[i] = k[i] ^ 0x5c
	}
	total := len(p1) + len(p2) + len(p3) + len(p4) + len(p5)
	var innerSum [sha256.Size]byte
	if total <= 256 {
		var buf [blockSize + 256]byte
		n := copy(buf[:], ipad[:])
		n += copy(buf[n:], p1)
		n += copy(buf[n:], p2)
		n += copy(buf[n:], p3)
		n += copy(buf[n:], p4)
		n += copy(buf[n:], p5)
		innerSum = sha256.Sum256(buf[:n])
	} else {
		h := sha256.New()
		h.Write(ipad[:])
		_, _ = io.WriteString(h, p1)
		_, _ = io.WriteString(h, p2)
		_, _ = io.WriteString(h, p3)
		_, _ = io.WriteString(h, p4)
		_, _ = io.WriteString(h, p5)
		h.Sum(innerSum[:0])
	}
	var outerBuf [blockSize + sha256.Size]byte
	copy(outerBuf[:blockSize], opad[:])
	copy(outerBuf[blockSize:], innerSum[:])
	return sha256.Sum256(outerBuf[:])
}

func errAuthFailed(user string) error {
	return pgproto.NewError(pgproto.SQLStateInvalidPassword,
		fmt.Sprintf("password authentication failed for user %q", user))
}

func malformedSCRAM() error {
	return pgproto.NewError(pgproto.SQLStateProtocolViolation, "malformed SCRAM message")
}
