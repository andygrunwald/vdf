package vdf

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Parser represents a parser.
type Parser struct {
	s   *Scanner
	buf struct {
		tok Token  // last read token
		lit string // last read literal
		n   int    // buffer size (max=1)
	}
}

// NewParser returns a new instance of Parser.
func NewParser(r io.Reader) *Parser {
	return &Parser{s: NewScanner(r)}
}

// scan returns the next token from the underlying scanner.
// If a token has been unscanned then read that instead.
func (p *Parser) scan(respectWhitespace bool) (Token, string) {
	// If we have a token on the buffer, then return it.
	if p.buf.n != 0 {
		p.buf.n = 0
		return p.buf.tok, p.buf.lit
	}

	// Otherwise read the next token from the scanner.
	tok, lit := p.s.Scan(respectWhitespace)

	// Save it to the buffer in case we unscan later.
	p.buf.tok, p.buf.lit = tok, lit

	return tok, lit
}

// unscan pushes the most recently read token back onto the buffer.
func (p *Parser) unscan() { p.buf.n = 1 }

// scanIgnoreWSAndComments ignores whitespace, end-of-line and comment tokens
// during scanning. It returns the next token + string that is not WS, EOL or CommentDoubleSlash.
func (p *Parser) scanIgnoreWSAndComments() (Token, string) {
	for {
		tok, lit := p.scan(false)

		// The text after a "//" would scan as idents, so a comment drops the rest of its line.
		if tok == CommentDoubleSlash {
			for tok != EOL && tok != EOF {
				tok, _ = p.scan(true)
			}
			// The scanner reports a NUL as EOF but can read past it, so EOF must stop here.
			if tok == EOF {
				return tok, ""
			}
			continue
		}
		if tok != WS && tok != EOL {
			return tok, lit
		}
	}
}

// Parse is the main entry point of the vdf parser.
// If parsed the complete VDF content and returns
// a map as a key / value pair.
// The value is a string (normal value) or a map[string]interface{}
// again if there is a nested structure.
func (p *Parser) Parse() (map[string]any, error) {
	m := make(map[string]any)

	// The first part is a simple ident (as a main map key)
	tok, lit, err := p.scanString()
	if err != nil {
		return nil, err
	}
	if tok != Ident {
		return nil, fmt.Errorf("found %q, expected an ident as a first part", lit)
	}
	key := lit

	tok, lit = p.scanIgnoreWSAndComments()
	if tok != CurlyBraceOpen {
		return nil, fmt.Errorf("found %q, expected a curly brace as second part (to open up the first level)", lit)
	}

	m[key], err = p.parseMap()
	if err != nil {
		return nil, err
	}

	// Only comments and conditionals may follow the root section. Anything else would be lost silently.
	tok, lit, err = p.scanString()
	if err != nil {
		return nil, err
	}
	if p.s.err != nil {
		return nil, p.s.err
	}
	if tok != EOF {
		return nil, fmt.Errorf("%w: unexpected %q after the root section", ErrNotValidFormat, lit)
	}
	return m, nil
}

// scanString returns the next quoted or bare string as an Ident, or the next structural token.
// A bare platform conditional such as [$WIN32] is skipped: the map has no way to hold one, and
// the package does not pick a platform, so the entry it guards is kept.
func (p *Parser) scanString() (Token, string, error) {
	for {
		tok, lit := p.scanIgnoreWSAndComments()
		switch tok {
		case QuotationMark:
			return p.scanIdentSurroundedQuotationMark()
		case Ident, Illegal, EscapeSequence:
			if bare := p.scanBare(lit); !isConditional(bare) {
				return Ident, bare, nil
			}
		case EOF, WS, EOL, CurlyBraceOpen, CurlyBraceClose, CommentDoubleSlash:
			return tok, lit, nil
		}
	}
}

func isConditional(bare string) bool {
	return strings.HasPrefix(bare, "[") && strings.HasSuffix(bare, "]")
}

// scanBare reads the rest of an unquoted string. Like Valve's KeyValues reader, it runs to the next
// whitespace, quotation mark or curly brace and keeps every other character, backslashes included.
func (p *Parser) scanBare(first string) string {
	var buf bytes.Buffer
	buf.WriteString(first)
	for {
		tok, lit := p.scan(true)
		switch tok {
		case Ident, Illegal, EscapeSequence, CommentDoubleSlash:
			buf.WriteString(lit)
		case EOF, WS, EOL, QuotationMark, CurlyBraceOpen, CurlyBraceClose:
			p.unscan()
			return buf.String()
		}
	}
}

// parseMap reads a section body after its opening brace. Open sections live on a slice rather than
// the call stack: Go aborts the process on stack exhaustion, so nesting depth may only cost heap.
func (p *Parser) parseMap() (map[string]any, error) {
	type section struct {
		m   map[string]any
		key string // the section's name in its parent
	}
	open := []section{{m: make(map[string]any)}}
	for {
		m := open[len(open)-1].m

		// At first: A key
		tok, key, err := p.scanString()
		if err != nil {
			return nil, err
		}
		switch tok {
		case Ident:
		case CurlyBraceClose:
			done := open[len(open)-1]
			open = open[:len(open)-1]
			if len(open) == 0 {
				return done.m, nil
			}
			mergeMap(open[len(open)-1].m, done.m, done.key)
			continue
		case EOF:
			return nil, p.eofError()
		case Illegal, WS, EOL, CurlyBraceOpen, QuotationMark, EscapeSequence, CommentDoubleSlash:
			return nil, fmt.Errorf("%w: unexpected %q where a key was expected", ErrNotValidFormat, key)
		}

		// After this: A value or a map again
		tok, lit, err := p.scanString()
		if err != nil {
			return nil, err
		}
		switch tok {
		case Ident:
			m[key] = lit
		case CurlyBraceOpen:
			open = append(open, section{m: make(map[string]any), key: key})
		case EOF:
			return nil, p.eofError()
		case Illegal, QuotationMark, EscapeSequence, WS, EOL, CurlyBraceClose, CommentDoubleSlash:
			return nil, fmt.Errorf("%w: unexpected %q where the value of %q was expected", ErrNotValidFormat, lit, key)
		}
	}
}

// eofError reports input that ends inside a section: a read error if one stopped the scanner, else a truncated document.
func (p *Parser) eofError() error {
	if p.s.err != nil {
		return p.s.err
	}

	return fmt.Errorf("%w: unexpected end of input inside a section", ErrNotValidFormat)
}

func (p *Parser) scanIdentSurroundedQuotationMark() (Token, string, error) {
	var buf bytes.Buffer
	escaped := false
	for {
		tok, lit := p.scan(true)
		if tok == EOF {
			if p.s.err != nil {
				return tok, "", p.s.err
			}
			return tok, "", ErrNotValidFormat
		}
		if tok == QuotationMark && !escaped {
			// We don`t unscan here, because
			// we don`t need this quotation mark anymore.
			break
		}

		// If the current character is escaped and it is NOT an escape sequence
		// set character handling back to normal.
		if escaped && tok != EscapeSequence {
			escaped = false
		}

		// If we have an escape sequence and the current state is not escaped
		// mark the next character as escaped.
		if tok == EscapeSequence && !escaped {
			escaped = true
			continue
		}

		buf.WriteString(lit)

		// If the current character is escaped and it is a backslash
		// reset the character handing.
		// This is only triggered if you want to add a \ into a key or a value.
		// Then you have to add "\\".
		if escaped && tok == EscapeSequence {
			escaped = false
		}
	}

	return Ident, buf.String(), nil
}

// VDF files can contain duplicate sections; like Valve's KeyValues, they merge recursively.
// Later scalar keys win over earlier ones, and when a section and a scalar share a name the later one wins.
func mergeMap(m, r map[string]any, key string) map[string]any {
	if t, ok := m[key].(map[string]any); ok {
		mergeInto(t, r)
	} else {
		m[key] = r
	}

	return m
}

func mergeInto(dst, src map[string]any) {
	type pair struct{ dst, src map[string]any }
	for pending := []pair{{dst, src}}; len(pending) > 0; {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for k, v := range next.src {
			sv, srcIsMap := v.(map[string]any)
			dv, dstIsMap := next.dst[k].(map[string]any)
			if srcIsMap && dstIsMap {
				pending = append(pending, pair{dv, sv})
			} else {
				next.dst[k] = v
			}
		}
	}
}
