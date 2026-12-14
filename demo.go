package casus

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Demo is a local simulation. The exit codes are produced by a small fixture
// worker. No external programs run and the example keys never leave this process.
func Demo() (Observations, error) {
	var o Observations
	dir, err := os.MkdirTemp("", "casus-")
	if err != nil {
		return o, err
	}
	defer os.RemoveAll(dir)
	dest := filepath.Join(dir, "artifact")
	original := bytes.Repeat([]byte("casus sample v1\n"), 8192)
	different := bytes.Clone(original)
	different[0] ^= 1
	o.Schema = Schema
	o.ArtifactBytes = int64(len(original))
	o.ArtifactSHA256 = digest(original)

	o.InterruptionExit, _, err = attempt(dest, original, o.ArtifactSHA256, len(original)/2)
	if err != nil {
		return o, err
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return o, errors.New("worker published an incomplete file")
	}
	code, reused, err := attempt(dest, original, o.ArtifactSHA256, len(original))
	if err != nil || code != 0 {
		return o, errors.Join(errors.New("worker could not finish the transfer"), err)
	}
	o.ResumedBytes = reused
	received, err := os.ReadFile(dest)
	if err != nil {
		return o, err
	}
	o.ReceivedSHA256 = digest(received)
	// A distinct valid file targeting the same path exposes silent replacement.
	o.DuplicateExit, _, err = attempt(dest, different, digest(different), len(different))
	if err != nil {
		return o, err
	}
	after, err := os.ReadFile(dest)
	if err != nil {
		return o, err
	}
	o.DuplicateUnchanged = bytes.Equal(received, after)
	badDest := filepath.Join(dir, "bad")
	o.BadInputExit, _, err = attempt(badDest, different, o.ArtifactSHA256, len(different))
	if err != nil {
		return o, err
	}
	if _, err := os.Lstat(badDest); !errors.Is(err, os.ErrNotExist) {
		return o, errors.New("worker published corrupt input")
	}

	left, right := fixtureKey("owner"), fixtureKey("witness")
	first := attest(left, original)
	compare := func(second *sample) string {
		return verdict(left.Public().(ed25519.PublicKey), right.Public().(ed25519.PublicKey), first, second)
	}
	o.MissingVerdict = compare(nil)
	o.ConflictVerdict = compare(attest(right, different))
	o.FinalVerdict = compare(attest(right, received))
	return o, nil
}

// attempt closes its file on each stop. The next invocation must recover the
// offset from the filesystem. Unrelated I/O failures never count as a refusal.
func attempt(dest string, data []byte, expected string, end int) (int, int64, error) {
	part := dest + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, 0, err
	}
	info, err := f.Stat()
	if err != nil || info.Size() > int64(end) {
		f.Close()
		return 0, 0, errors.Join(errors.New("invalid partial file"), err)
	}
	offset := info.Size()
	_, err = f.Write(data[offset:end])
	if err := errors.Join(err, f.Close()); err != nil {
		return 0, offset, err
	}
	if end < len(data) {
		return 2, offset, nil
	}
	defer os.Remove(part)
	full, err := os.ReadFile(part)
	if err != nil {
		return 0, offset, err
	}
	if digest(full) != expected {
		return 1, offset, nil
	}
	if err := os.Link(part, dest); errors.Is(err, os.ErrExist) {
		return 1, offset, nil
	} else {
		return 0, offset, err
	}
}

// Public, deterministic keys solely for the simulation.
func fixtureKey(role string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("casus/demo/v1/" + role))
	return ed25519.NewKeyFromSeed(seed[:])
}

type sample struct{ hash, signature []byte }

func attest(key ed25519.PrivateKey, data []byte) *sample {
	h := sha256.Sum256(data)
	return &sample{h[:], ed25519.Sign(key, h[:])}
}

func verdict(a, b ed25519.PublicKey, first, second *sample) string {
	switch {
	case first == nil || second == nil:
		return "unavailable"
	case bytes.Equal(a, b) || !ed25519.Verify(a, first.hash, first.signature) || !ed25519.Verify(b, second.hash, second.signature):
		return "unverifiable"
	case !bytes.Equal(first.hash, second.hash):
		return "signed_mismatch"
	default:
		return "reproduced"
	}
}
