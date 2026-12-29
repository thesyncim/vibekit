// Package pgproto provides PostgreSQL frontend/backend protocol v3.0 wire
// vocabulary, SQLSTATE error types, bounded framing readers, sticky-error
// field cursors, message decoders, and zero-copy Bind parameter views.
//
// Everything here is transcribed from the PostgreSQL v3.0 protocol
// specification with zero cgo, zero unsafe, and zero external dependencies.
package pgproto

import (
	"errors"
	"fmt"
)

// Frontend message tags: what a client sends after the startup packet.
const (
	MsgBind         = 'B'
	MsgClose        = 'C'
	MsgCopyData     = 'd'
	MsgCopyDone     = 'c'
	MsgCopyFail     = 'f'
	MsgDescribe     = 'D'
	MsgExecute      = 'E'
	MsgFlush        = 'H'
	MsgFunctionCall = 'F'
	MsgParse        = 'P'
	// MsgPasswordOrSASL is 'p' for every authentication reply the frontend sends.
	MsgPasswordOrSASL = 'p'
	MsgQuery          = 'Q'
	MsgSync           = 'S'
	MsgTerminate      = 'X'
)

// Backend message tags: what a server sends.
const (
	MsgAuthentication       = 'R'
	MsgBackendKeyData       = 'K'
	MsgBindComplete         = '2'
	MsgCloseComplete        = '3'
	MsgCommandComplete      = 'C'
	MsgCopyInResponse       = 'G'
	MsgCopyOutResponse      = 'H'
	MsgDataRow              = 'D'
	MsgEmptyQuery           = 'I'
	MsgErrorResponse        = 'E'
	MsgNoData               = 'n'
	MsgNoticeResponse       = 'N'
	MsgNotificationResponse = 'A'
	MsgParameterDesc        = 't'
	MsgParameterStatus      = 'S'
	MsgParseComplete        = '1'
	MsgPortalSuspended      = 's'
	MsgReadyForQuery        = 'Z'
	MsgRowDescription       = 'T'
)

// Authentication request subtypes (int32 following the 'R' tag).
const (
	AuthOK                = 0
	AuthCleartextPassword = 3
	AuthSASL              = 10
	AuthSASLContinue      = 11
	AuthSASLFinal         = 12
)

// Describe and Close target selectors.
const (
	TargetStatement = 'S'
	TargetPortal    = 'P'
)

// Startup packet protocol version and request codes.
const (
	ProtocolVersion30 = 196608 // 3<<16 | 0
	CodeCancelRequest = 80877102
	CodeSSLRequest    = 80877103
	CodeGSSENCRequest = 80877104
)

// Parameter and result column format codes.
const (
	FormatText   = 0
	FormatBinary = 1
)

// ReadyForQuery transaction status bytes.
const (
	StatusIdle    = 'I'
	StatusInTx    = 'T'
	StatusFailedT = 'E'
)

// Common PostgreSQL type OIDs.
const (
	OIDBool        = 16
	OIDInt8        = 20
	OIDInt2        = 21
	OIDInt4        = 23
	OIDText        = 25
	OIDJSON        = 114
	OIDDate        = 1082
	OIDTime        = 1083
	OIDTimestamp   = 1114
	OIDTimestamptz = 1184
	OIDInterval    = 1186
	OIDTimetz      = 1266
	OIDNumeric     = 1700
	OIDVoid        = 2278
	OIDUUID        = 2950
	OIDJSONB       = 3802
)

// Protocol safety bounds.
const (
	MaxMessageBody         = 16 << 20
	MaxStartupPacket       = 10000
	RetainedBuffer         = 1 << 16
	MaxIdentifier          = 256
	MaxStatements          = 1024
	MaxPortals             = 1024
	MaxSimpleStatements    = 1024
	MaxResultColumns       = 1024
	MaxPreparedInputBytes  = MaxMessageBody
	MaxPreparedBindBytes   = MaxMessageBody
	MaxPortalBytes         = MaxMessageBody
	MaxDataRowBytes        = MaxMessageBody
	MaxRowDescriptionBytes = MaxMessageBody
	MaxErrorFieldBytes     = 4 << 10
	MaxParameters          = 32767
)

// Standard PostgreSQL SQLSTATE codes used across wire framing, authentication,
// and COPY parsing.
const (
	SQLStateSyntaxError               = "42601"
	SQLStateInvalidSchemaName         = "3F000"
	SQLStateFeatureNotSupported       = "0A000"
	SQLStateProtocolViolation         = "08P01"
	SQLStateInvalidPassword           = "28P01"
	SQLStateInvalidAuthorization      = "28000"
	SQLStateCannotConnectNow          = "57P03"
	SQLStateInternalError             = "XX000"
	SQLStateInvalidParameterValue     = "22023"
	SQLStateInvalidTextRepresentation = "22P02"
	SQLStateNumericValueOutOfRange    = "22003"
	SQLStateBadCopyFileFormat         = "22P04"
)

// Error carries a PostgreSQL SQLSTATE code, message, and optional 1-based
// character Position for wire protocol diagnostics.
type Error struct {
	Code     string
	Message  string
	Position int
}

// NewError constructs an Error with the given SQLSTATE code and message.
func NewError(code, msg string) *Error {
	return &Error{Code: code, Message: msg}
}

// NewErrorAt constructs an Error with a 1-based character Position.
func NewErrorAt(code, msg string, position int) *Error {
	return &Error{Code: code, Message: msg, Position: position}
}

// SQLState returns the five-character PostgreSQL SQLSTATE code.
func (e *Error) SQLState() string {
	if e == nil {
		return ""
	}
	return e.Code
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// SQLStateOr returns the SQLSTATE carried by err (via SQLState() string), or
// fallback if err does not carry one.
func SQLStateOr(err error, fallback string) string {
	var coded interface{ SQLState() string }
	if errors.As(err, &coded) {
		if code := coded.SQLState(); code != "" {
			return code
		}
	}
	return fallback
}
