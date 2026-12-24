package integrity

import (
	"regexp"
	"strconv"
	"strings"
)

// lineKind is what an ffmpeg/ffprobe error line says about the file.
type lineKind int

const (
	// lineIgnored is noise that says nothing about the file (muxer timestamps, deprecations)
	lineIgnored lineKind = iota
	// lineError is a decode error the player can usually conceal (a damaged frame or packet)
	lineError
	// lineFatal says the file is broken: truncated, unreadable header, missing index
	lineFatal
)

// fatalPatterns are lowercase substrings of the lines that make a file corrupt by themselves.
var fatalPatterns = []string{
	"moov atom not found",
	"invalid data found when processing input",
	"partial file",
	"error reading header",
	"could not find codec parameters",
	"truncating packet",
	"premature end",
	"unexpected end of file",
	"ebml header parsing failed",
	"invalid ebml",
	"stream ends prematurely",
	"error opening input",
	"no such file or directory",
	"permission denied",
	"input/output error",
}

// ignoredPatterns are lowercase substrings of lines that are not about the file's integrity.
var ignoredPatterns = []string{
	"deprecated pixel format",
	"non monotonically increasing dts",
	"application provided invalid",
	"timestamps are unset",
	"could not update timestamps",
	"no accelerated colorspace conversion",
	"guessed channel layout",
	"estimating duration from bitrate",
	"qscale is ignored",
	"[null @",
}

// errorPatterns are lowercase substrings of per-packet decode errors: checked before the
// fatal patterns ("Error while decoding stream #0:0: Invalid data found when processing input"
// is one damaged packet, not an unreadable file).
var errorPatterns = []string{
	"error while decoding stream",
	"error submitting packet to decoder",
}

var lastRepeatedRe = regexp.MustCompile(`(?i)last message repeated (\d+) times?`)

// classifyLine tells what one error line says about the file.
func classifyLine(line string) lineKind {
	l := strings.ToLower(strings.TrimSpace(line))
	if l == "" {
		return lineIgnored
	}
	for _, p := range ignoredPatterns {
		if strings.Contains(l, p) {
			return lineIgnored
		}
	}
	for _, p := range errorPatterns {
		if strings.Contains(l, p) {
			return lineError
		}
	}
	for _, p := range fatalPatterns {
		if strings.Contains(l, p) {
			return lineFatal
		}
	}
	return lineError
}

// repeatCount returns N for a "Last message repeated N times" line (0 otherwise).
func repeatCount(line string) int {
	m := lastRepeatedRe.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// lineStats is what a set of error lines adds up to.
type lineStats struct {
	errors int      // decode errors (fatal ones included)
	fatal  []string // the fatal lines
	kept   []string // the lines worth showing (errors and fatal ones), in order
}

// analyzeLines classifies the error lines of one ffmpeg/ffprobe run. dropped is the number
// of lines the runner did not keep (counted as errors: only error lines are printed).
func analyzeLines(lines []string, dropped int) lineStats {
	var st lineStats
	lastKind := lineIgnored
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if n := repeatCount(line); n > 0 {
			// "Last message repeated N times" repeats the line before it
			if lastKind != lineIgnored {
				st.errors += n
			}
			continue
		}
		kind := classifyLine(line)
		lastKind = kind
		switch kind {
		case lineIgnored:
			continue
		case lineFatal:
			st.fatal = append(st.fatal, line)
		}
		st.errors++
		st.kept = append(st.kept, line)
	}
	st.errors += dropped
	return st
}

// Verdict folds the findings of a check into a status.
//
//   - unreadable: the file cannot be opened (missing, permissions, I/O error)
//   - corrupt: a fatal finding (truncated, broken header or index, nothing decoded where frames
//     are expected) or at least corruptThreshold decode errors
//   - warning: some decode errors or an oddity (unknown duration, low bitrate...)
//   - ok: nothing found
func Verdict(unreadable bool, fatalFindings, warnFindings []string, errorCount, corruptThreshold int) Status {
	switch {
	case unreadable:
		return StatusUnreadable
	case len(fatalFindings) > 0:
		return StatusCorrupt
	case corruptThreshold > 0 && errorCount >= corruptThreshold:
		return StatusCorrupt
	case errorCount > 0 || len(warnFindings) > 0:
		return StatusWarning
	default:
		return StatusOK
	}
}
