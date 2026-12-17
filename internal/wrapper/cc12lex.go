package wrapper

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// CC12 trial lexer: a deliberately small tokeniser used ONLY to probe
// the CC12.7 contract questions that can be answered without the
// compiler owner's grammar: (a) can per-file workers produce identical
// token/span streams regardless of scheduling, and (b) what does
// tokenisation of a changed-file delta cost at 1/2/4/8 workers?
//
// This is NOT an ANTLR-equivalent frontend. It has no grammar, no
// predicates/semantic actions, no error recovery model, and its token
// kinds will diverge from the real lexer in corners the trial does
// not probe. Nothing in production routes on its output; the trial
// runner below only logs digests/timings to shadow-v2 (see
// docs/architecture/cc12/TRIAL.md).

type lexKind string

const (
	lexIdent   lexKind = "ident"
	lexNumber  lexKind = "number"
	lexString  lexKind = "string"
	lexComment lexKind = "comment"
	lexSymbol  lexKind = "symbol"
	lexEOF     lexKind = "eof"
)

// lexToken is one token with byte span [Start,End) and 1-based
// line / rune-column of its first rune (contract A, token row).
type lexToken struct {
	Kind  lexKind
	Text  string
	Start int
	End   int
	Line  int
	Col   int
}

var lexMultiSymbols = []string{
	"...", "?.", "::", "->", "=>", "==", "!=", "<=", ">=",
	"&&", "||", "++", "--", "+=", "-=", "*=", "/=", "%=", "<<", ">>",
}

// lexFCG tokenises src. It stops at the first lexical error
// (unterminated string/comment) and returns the tokens collected so
// far plus the error; callers must treat err != nil as "stream is a
// prefix", matching the trial's digest contract.
func lexFCG(src []byte) ([]lexToken, error) {
	var toks []lexToken
	i, line, col := 0, 1, 1
	adv := func(n int) {
		for _, r := range string(src[i : i+n]) {
			if r == '\n' {
				line++
				col = 1
			} else if r != '\r' {
				col++
			} else {
				col = 1
			}
		}
		i += n
	}
	push := func(kind lexKind, start, sLine, sCol int) {
		toks = append(toks, lexToken{Kind: kind, Text: string(src[start:i]), Start: start, End: i, Line: sLine, Col: sCol})
	}
	for i < len(src) {
		r, size := utf8.DecodeRune(src[i:])
		if r == utf8.RuneError && size == 1 {
			return toks, fmt.Errorf("invalid utf8 at byte %d", i)
		}
		start, sLine, sCol := i, line, col
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			// CRLF counts as one newline for line tracking.
			if r == '\r' && i+1 < len(src) && src[i+1] == '\n' {
				adv(2)
			} else {
				adv(size)
			}
		case r == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				_, s := utf8.DecodeRune(src[i:])
				adv(s)
			}
			push(lexComment, start, sLine, sCol)
		case r == '/' && i+1 < len(src) && src[i+1] == '*':
			adv(2)
			closed := false
			for i < len(src) {
				if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
					adv(2)
					closed = true
					break
				}
				_, s := utf8.DecodeRune(src[i:])
				adv(s)
			}
			if !closed {
				return toks, fmt.Errorf("unterminated block comment at byte %d", start)
			}
			push(lexComment, start, sLine, sCol)
		case r == '"' || r == '\'':
			quote := r
			adv(size)
			closed := false
			for i < len(src) {
				c := src[i]
				if c == '\\' {
					adv(1)
					if i < len(src) {
						_, s := utf8.DecodeRune(src[i:])
						adv(s)
					}
					continue
				}
				if rune(c) == quote {
					adv(1)
					closed = true
					break
				}
				if c == '\n' {
					break
				}
				_, s := utf8.DecodeRune(src[i:])
				adv(s)
			}
			if !closed {
				return toks, fmt.Errorf("unterminated string at byte %d", start)
			}
			push(lexString, start, sLine, sCol)
		case unicode.IsDigit(r) || (r == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			if r == '0' && i+1 < len(src) && (src[i+1] == 'x' || src[i+1] == 'X') {
				adv(2)
				for i < len(src) && isHex(src[i]) {
					adv(1)
				}
			} else {
				for i < len(src) {
					c := src[i]
					if (c >= '0' && c <= '9') || c == '.' || c == '_' {
						adv(1)
						continue
					}
					if c == 'e' || c == 'E' {
						adv(1)
						if i < len(src) && (src[i] == '+' || src[i] == '-') {
							adv(1)
						}
						continue
					}
					break
				}
			}
			push(lexNumber, start, sLine, sCol)
		case unicode.IsLetter(r) || r == '_' || r == '$':
			for i < len(src) {
				r2, s2 := utf8.DecodeRune(src[i:])
				if !unicode.IsLetter(r2) && !unicode.IsDigit(r2) && r2 != '_' && r2 != '$' {
					break
				}
				adv(s2)
			}
			push(lexIdent, start, sLine, sCol)
		default:
			matched := ""
			for _, m := range lexMultiSymbols {
				if strings.HasPrefix(string(src[i:]), m) {
					matched = m
					break
				}
			}
			if matched != "" {
				adv(len(matched))
			} else {
				adv(size)
			}
			push(lexSymbol, start, sLine, sCol)
		}
	}
	toks = append(toks, lexToken{Kind: lexEOF, Start: len(src), End: len(src), Line: line, Col: col})
	return toks, nil
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// lexFileDigest tokenises one file and folds kind/text/span/line/col
// of every token (plus any lex error) into a digest. Two runs over
// the same bytes must agree bit-for-bit; that agreement across
// worker counts is the whole trial assertion.
func lexFileDigest(path string) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	toks, lexErr := lexFCG(src)
	h := sha256.New()
	for _, t := range toks {
		fmt.Fprintf(h, "%s\x00%s\x00%d\x00%d\x00%d\x00%d\x00", t.Kind, t.Text, t.Start, t.End, t.Line, t.Col)
	}
	if lexErr != nil {
		fmt.Fprintf(h, "lexerr\x00%s", lexErr.Error())
		// Surface the lex error so probe callers count the file as
		// errored; the digest still covers the partial stream.
		return hex.EncodeToString(h.Sum(nil)), lexErr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type lexProbeResult struct {
	Digest  string
	Files   int
	Errs    int
	Ms      int64
	Workers int
}

// lexProbeFiles digests paths (already in deterministic order) with
// the given worker count. Each worker owns one file at a time and
// writes only its own result slot; the coordinator folds slots in
// input order, so the combined digest cannot depend on completion
// order — the CC12.4/coordinator rule in miniature.
func lexProbeFiles(paths []string, workers int) lexProbeResult {
	if workers < 1 {
		workers = 1
	}
	digests := make([]string, len(paths))
	errs := make([]bool, len(paths))
	t0 := time.Now()
	if workers == 1 || len(paths) <= 1 {
		for i, p := range paths {
			d, err := lexFileDigest(p)
			digests[i], errs[i] = d, err != nil
		}
	} else {
		var wg sync.WaitGroup
		jobs := make(chan int)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					d, err := lexFileDigest(paths[i])
					digests[i], errs[i] = d, err != nil
				}
			}()
		}
		for i := range paths {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
	}
	h := sha256.New()
	nErr := 0
	for i := range paths {
		if errs[i] {
			nErr++
			fmt.Fprintf(h, "%s\x00ERR\x00", paths[i])
		} else {
			fmt.Fprintf(h, "%s\x00%s\x00", paths[i], digests[i])
		}
	}
	return lexProbeResult{
		Digest: hex.EncodeToString(h.Sum(nil)), Files: len(paths), Errs: nErr,
		Ms: time.Since(t0).Milliseconds(), Workers: workers,
	}
}

// sortedLexPaths returns paths sorted so probe input order is stable
// across runs regardless of map iteration in the caller.
func sortedLexPaths(paths []string) []string {
	out := append([]string(nil), paths...)
	sort.Strings(out)
	return out
}
