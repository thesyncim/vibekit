package pgscram

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
	"testing"

	"github.com/thesyncim/vibekit/pgproto"
	"github.com/thesyncim/vibekit/saslprep"
)

func buildSASLInitial(mech, clientFirst string) []byte {
	var b []byte
	b = append(b, mech...)
	b = append(b, 0)
	b = binary.BigEndian.AppendUint32(b, uint32(len(clientFirst)))
	b = append(b, clientFirst...)
	return b
}

func computeClientFinal(t *testing.T, password, gs2, bare, serverFirst string) (clientFinal []byte, wantServerSig string) {
	t.Helper()
	norm, err := saslprep.Normalize(password)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(serverFirst, ",")
	nonce := strings.TrimPrefix(parts[0], "r=")
	salt, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(parts[1], "s="))
	if err != nil {
		t.Fatal(err)
	}
	iters, err := strconv.Atoi(strings.TrimPrefix(parts[2], "i="))
	if err != nil {
		t.Fatal(err)
	}
	salted, err := pbkdf2.Key(sha256.New, norm, salt, iters, sha256.Size)
	if err != nil {
		t.Fatal(err)
	}
	clientKey := macArray(salted, "Client Key")
	storedKey := sha256.Sum256(clientKey[:])
	serverKey := macArray(salted, "Server Key")
	withoutProof := "c=" + base64.StdEncoding.EncodeToString([]byte(gs2)) + ",r=" + nonce
	clientSig := macParts(storedKey[:], bare, ",", serverFirst, ",", withoutProof)
	var proof [sha256.Size]byte
	for i := range proof {
		proof[i] = clientKey[i] ^ clientSig[i]
	}
	serverSig := macParts(serverKey[:], bare, ",", serverFirst, ",", withoutProof)
	return []byte(withoutProof + ",p=" + base64.StdEncoding.EncodeToString(proof[:])), "v=" + base64.StdEncoding.EncodeToString(serverSig[:])
}

func TestVerifierEncodeParseRoundTrip(t *testing.T) {
	v, err := NewVerifier("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseVerifier(enc)
	if err != nil {
		t.Fatal(err)
	}
	reenc, err := got.Encode()
	if err != nil || reenc != enc {
		t.Fatalf("round-trip mismatch: got %q want %q err=%v", reenc, enc, err)
	}
}

func TestSCRAMHandshakeSuccessAndFailures(t *testing.T) {
	v, err := NewVerifier("p@ssw0rd")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(func(user string) (Verifier, bool, error) {
		if user == "alice" {
			return v, true, nil
		}
		return Verifier{}, false, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Happy path with GS2 flag "y" (client supports -PLUS, server does not).
	ex, err := srv.Start("alice")
	if err != nil {
		t.Fatal(err)
	}
	gs2, bare := "y,,", "n=,r=clientNonce123"
	sf, err := ex.HandleClientFirst(buildSASLInitial(Mechanism, gs2+bare))
	if err != nil {
		t.Fatal(err)
	}
	cf, wantSig := computeClientFinal(t, "p@ssw0rd", gs2, bare, string(sf))
	gotSig, err := ex.HandleClientFinal(cf)
	if err != nil || string(gotSig) != wantSig {
		t.Fatalf("server final mismatch: got=%q want=%q err=%v", gotSig, wantSig, err)
	}

	// Wrong password fails with SQLSTATE 28P01.
	exBad, _ := srv.Start("alice")
	sfBad, _ := exBad.HandleClientFirst(buildSASLInitial(Mechanism, "n,,"+bare))
	cfBad, _ := computeClientFinal(t, "wrong", "n,,", bare, string(sfBad))
	if _, err := exBad.HandleClientFinal(cfBad); pgproto.SQLStateOr(err, "") != pgproto.SQLStateInvalidPassword {
		t.Fatalf("want 28P01 for wrong password, got %v", err)
	}

	// Unknown user takes mock path and fails with SQLSTATE 28P01.
	exUnk, _ := srv.Start("mallory")
	sfUnk, _ := exUnk.HandleClientFirst(buildSASLInitial(Mechanism, "n,,"+bare))
	cfUnk, _ := computeClientFinal(t, "p@ssw0rd", "n,,", bare, string(sfUnk))
	if _, err := exUnk.HandleClientFinal(cfUnk); pgproto.SQLStateOr(err, "") != pgproto.SQLStateInvalidPassword {
		t.Fatalf("want 28P01 for unknown user, got %v", err)
	}

	// Channel-binding downgrade detection (sent y,,, echoed n,,).
	exDG, _ := srv.Start("alice")
	sfDG, _ := exDG.HandleClientFirst(buildSASLInitial(Mechanism, "y,,"+bare))
	cfDG, _ := computeClientFinal(t, "p@ssw0rd", "n,,", bare, string(sfDG))
	if _, err := exDG.HandleClientFinal(cfDG); pgproto.SQLStateOr(err, "") != pgproto.SQLStateInvalidAuthorization {
		t.Fatalf("want 28000 for GS2 downgrade, got %v", err)
	}

	// PLUS mechanism rejected cleanly with 0A000.
	exPlus, _ := srv.Start("alice")
	if _, err := exPlus.HandleClientFirst(buildSASLInitial("SCRAM-SHA-256-PLUS", "p=tls-server-end-point,,"+bare)); pgproto.SQLStateOr(err, "") != pgproto.SQLStateFeatureNotSupported {
		t.Fatalf("want 0A000 for -PLUS, got %v", err)
	}
}
