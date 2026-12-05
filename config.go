package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Display modes describe the flags stored by MSFS 2024
type mode int

const (
	unknown mode = iota
	fullscreen
	windowed
	borderless
)

var modeNames = [...]string{"Unknown", "Fullscreen", "Windowed", "Borderless"}
var flagNames = [...]string{"Windowed", "FullscreenBorderless", "Fullscreen"}
var modeFlags = [...][3]byte{{}, {'0', '0', '1'}, {'1', '0', '0'}, {'0', '1', '0'}}

type displayFlag struct {
	start, end int
	indent     string
	value      string
}

type videoBlock struct {
	flags      [3]displayFlag
	close      int
	indent     string
	eol        string
	width, bom int
	bigEndian  bool
}

// inspectVideo finds the first top-level Video block and records byte ranges
func inspectVideo(raw []byte) (videoBlock, error) {
	b := videoBlock{width: 1, indent: "  ", eol: "\n"}
	switch {
	case bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}):
		b.bom = 3
	case bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		b.width, b.bom = 2, 2
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}):
		b.width, b.bom, b.bigEndian = 2, 2, true
	}
	// Project only ASCII syntax so unrelated bytes never pass through a decoder
	plain := raw[b.bom:]
	if b.width == 2 {
		if len(plain)%2 != 0 {
			return b, errors.New("incomplete UTF-16 code unit")
		}
		ascii := make([]byte, len(plain)/2)
		for i := range ascii {
			pair := plain[i*2 : i*2+2]
			lo, hi := pair[0], pair[1]
			if b.bigEndian {
				lo, hi = hi, lo
			}
			ascii[i] = 0x80
			if hi == 0 && lo < 0x80 {
				ascii[i] = lo
			}
		}
		plain = ascii
	}

	depth, found := 0, false
	for offset := 0; offset < len(plain); {
		end := bytes.IndexAny(plain[offset:], "\r\n")
		if end < 0 {
			end = len(plain) - offset
		}
		end += offset
		next := end
		if next < len(plain) {
			next++
			if plain[end] == '\r' && next < len(plain) && plain[next] == '\n' {
				next++
			}
		}
		line := string(plain[offset:end])
		body := strings.TrimLeft(line, " \t")
		switch {
		case strings.HasPrefix(body, "{"):
			header := strings.Fields(strings.TrimSpace(body[1:]))
			if depth == 0 && len(header) > 0 && strings.EqualFold(header[0], "Video") {
				if len(header) != 1 || end == next {
					return b, errors.New("invalid Video section header")
				}
				found, b.eol = true, string(plain[end:next])
			}
			depth++
		case strings.HasPrefix(body, "}"):
			if found && depth == 1 {
				tail := strings.TrimSpace(body[1:])
				if tail != "" && !isComment(tail) {
					return b, errors.New("invalid Video section ending")
				}
				b.close = offset
				return b, nil
			}
			if depth == 0 {
				return b, errors.New("unexpected section ending before Video")
			}
			depth--
		case found && depth == 1:
			if err := b.readFlag(line, body, offset); err != nil {
				return b, err
			}
		}
		offset = next
	}
	if found {
		return b, errors.New("Video section has no closing brace")
	}
	return b, errors.New("Video section is missing")
}

// isComment recognizes inline comments without changing them
func isComment(text string) bool {
	return strings.HasPrefix(text, "#") || strings.HasPrefix(text, ";") || strings.HasPrefix(text, "//")
}

// readFlag isolates the numeric token from its surrounding whitespace and comments
func (b *videoBlock) readFlag(line, body string, offset int) error {
	key, rest, _ := strings.Cut(body, " ")
	if tab := strings.IndexByte(key, '\t'); tab >= 0 {
		key, rest = key[:tab], body[tab+1:]
	}
	for i, name := range flagNames {
		if !strings.EqualFold(key, name) {
			continue
		}
		if b.flags[i].value != "" {
			return fmt.Errorf("duplicate %s in Video", name)
		}
		value := strings.TrimLeft(rest, " \t")
		length := strings.IndexAny(value, " \t;#/")
		if length < 0 {
			length = len(value)
		}
		token := value[:length]
		digits := token
		if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
			digits = digits[1:]
		}
		if digits == "" || strings.ContainsFunc(digits, func(c rune) bool { return c < '0' || c > '9' }) {
			return fmt.Errorf("%s has an invalid value in Video", name)
		}
		tail := strings.TrimSpace(value[length:])
		if tail != "" && !isComment(tail) {
			return fmt.Errorf("%s has unexpected text in Video", name)
		}
		start := offset + len(line) - len(value)
		indent := line[:len(line)-len(body)]
		b.flags[i] = displayFlag{start, start + length, indent, token}
	}
	return nil
}

// currentMode recognizes partial flags when the recorded values agree
func (b videoBlock) currentMode() mode {
	w, fb := b.flags[0].value, b.flags[1].value
	wi, wErr := strconv.Atoi(w)
	fbi, fbErr := strconv.Atoi(fb)
	// An absent flag can be inferred, while a present non-binary value is ambiguous
	if (w != "" && (wErr != nil || wi < 0 || wi > 1)) ||
		(fb != "" && (fbErr != nil || fbi < 0 || fbi > 1)) {
		return unknown
	}
	switch {
	case w == "" && fb == "":
		// The optional legacy flag is a fallback only when both main flags are absent
		if fs, err := strconv.Atoi(b.flags[2].value); err == nil && fs == 1 {
			return fullscreen
		}
	case wi == 1 && fbi == 0:
		return windowed
	case fbi == 1 && wi == 0:
		return borderless
	case wi == 0 && fbi == 0:
		return fullscreen
	}
	return unknown
}

// setMode replaces tokens and inserts missing required keys in the original encoding
func (b videoBlock) setMode(raw []byte, target mode) []byte {
	flags := modeFlags[target]
	var changed []displayFlag
	var missing []int
	indent := b.indent
	for i, flag := range b.flags {
		if flag.value != "" {
			changed = append(changed, flag)
		} else if i < 2 {
			missing = append(missing, i)
		}
	}
	slices.SortFunc(changed, func(a, c displayFlag) int { return a.start - c.start })
	if len(changed) > 0 {
		indent = changed[0].indent
	}
	result := make([]byte, 0, len(raw)+96)
	last := 0
	for _, flag := range changed {
		start, end := b.bom+flag.start*b.width, b.bom+flag.end*b.width
		i := slices.Index(b.flags[:], flag)
		result = append(result, raw[last:start]...)
		result = b.appendASCII(result, string(flags[i]))
		last = end
	}
	closeAt := b.bom + b.close*b.width
	result = append(result, raw[last:closeAt]...)
	for _, i := range missing {
		result = b.appendASCII(result, indent+flagNames[i]+" "+string(flags[i])+b.eol)
	}
	return append(result, raw[closeAt:]...)
}

// appendASCII encodes only new flag text
func (b videoBlock) appendASCII(dst []byte, text string) []byte {
	for i := range len(text) {
		if b.width == 2 && b.bigEndian {
			dst = append(dst, 0)
		}
		dst = append(dst, text[i])
		if b.width == 2 && !b.bigEndian {
			dst = append(dst, 0)
		}
	}
	return dst
}

// readMode returns the current mode or the reason editing is unavailable
func readMode(path string) (mode, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return unknown, err
	}
	block, err := inspectVideo(raw)
	if err != nil {
		return unknown, err
	}
	return block.currentMode(), nil
}
