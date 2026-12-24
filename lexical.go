package designation

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
)

const (
	lexicalModel = "simhash-64-v1"
	// Fewer words than this say too little for a similarity code.
	minSignalWords = 10
)

// normalise is rule v1: drop a BOM, collapse every run of Unicode whitespace to one
// space, trim. strings.Fields splits on the White_Space property, NBSP included.
func normalise(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\ufeff", ""), "\uFFFD")
	return strings.Join(strings.Fields(s), " ")
}

func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// descriptionHash is empty for an empty description, so "no text" is never an alias.
func descriptionHash(description string) string {
	n := normalise(description)
	if n == "" {
		return ""
	}
	return hashHex(n)
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Words every text shares; they would make unrelated projects look alike.
var stopWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an and any are as at be but by can do does each for from
		has have how i if in into is it its more my no not of on one only or our out so than that
		the their them then there this to up use used uses was we what when where which will with
		you your`) {
		m[w] = true
	}
	return m
}()

// simhash votes per bit over the distinct words that carry meaning. ok is false when the
// text is too short to say anything.
func simhash(normalised string) (code string, ok bool) {
	ws := words(normalised)
	if len(ws) < minSignalWords {
		return "", false
	}
	seen := map[string]bool{}
	var votes [64]int
	add := func(feature string) {
		sum := sha256.Sum256([]byte(feature))
		h := binary.BigEndian.Uint64(sum[:8])
		for i := range votes {
			if h>>i&1 == 1 {
				votes[i]++
			} else {
				votes[i]--
			}
		}
	}
	for _, w := range ws {
		if !seen[w] && !stopWords[w] {
			seen[w] = true
			add(w)
		}
	}
	if len(seen) == 0 {
		return "", false
	}
	var out uint64
	for i, v := range votes {
		if v > 0 {
			out |= 1 << i
		}
	}
	return fmt.Sprintf("%016x", out), true
}

// distance counts differing bits: 0 is the same wording, about 32 is unrelated.
func distance(a, b string) (int, bool) {
	x, err1 := strconv.ParseUint(a, 16, 64)
	y, err2 := strconv.ParseUint(b, 16, 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return bits.OnesCount64(x ^ y), true
}
