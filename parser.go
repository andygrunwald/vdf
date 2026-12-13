package vdf

import (
	"bytes"
	"fmt"
	"io"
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

// unscan pushes the previously read token back onto the buffer.
func (p *Parser) unscan() { p.buf.n = 1 }

// scanIgnoreWSAndComments ignores whitespace, end-of-line and comment tokens
// during scanning. It returns the next token + string that is not WS, EOL or CommentDoubleSlash.
// It loops instead of recursing, so a long run of comment lines cannot overflow the stack.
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
// The value is a string (normal value) or a map[string]any
// again if there is a nested structure.
func (p *Parser) Parse() (map[string]any, error) {
	m := make(map[string]any)
	key := ""

	// The first part is a simple ident (as a main map key)
	tok, lit, err := p.scanMapKey()
	if err != nil {
		return nil, err
	}
	if p.s.err != nil {
		return nil, p.s.err
	}
	if tok != Ident {
		return nil, fmt.Errorf("found %q, expected an ident as a first part", lit)
	}
	key = lit

	tok, lit = p.scanIgnoreWSAndComments()
	if p.s.err != nil {
		return nil, p.s.err
	}
	if tok != CurlyBraceOpen {
		return nil, fmt.Errorf("found %q, expected a curly brace as second part (to open up the first level)", lit)
	}

	m[key], err = p.parseMap()
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (p *Parser) scanMapKey() (Token, string, error) {
	tok, lit := p.scanIgnoreWSAndComments()

	// Get the key
	if tok == QuotationMark {
		return p.scanIdentSurroundedQuotationMark()
	} else if tok == Ident {
		return tok, lit, nil
	}

	return Illegal, lit, nil
}

// parseMap reads a section body after its opening brace. Open sections live on a slice rather than
// the call stack: Go aborts the process on stack exhaustion, so nesting depth may only cost heap.
// A token that cannot start a key or a value closes the current section.
func (p *Parser) parseMap() (map[string]any, error) {
	type section struct {
		m   map[string]any
		key string // the section's name in its parent
	}
	open := []section{{m: make(map[string]any)}}

	// closeSection ends the innermost section and reports whether it was the outermost one.
	closeSection := func() bool {
		done := open[len(open)-1]
		open = open[:len(open)-1]
		if len(open) == 0 {
			return true
		}
		mergeMap(open[len(open)-1].m, done.m, done.key)
		return false
	}

	var err error
	key := ""
	for {
		m := open[len(open)-1].m

		// At first: A key
		tok, lit := p.scanIgnoreWSAndComments()
		switch tok {
		case QuotationMark:
			_, key, err = p.scanIdentSurroundedQuotationMark()
			if err != nil {
				return nil, err
			}
		case Ident:
			key = lit

			// The default statement would also cover tokens like:
			//	- CommentDoubleSlash
			//		|-> Should in theory never happen, because comments
			//			are handled by scanIgnoreWSAndComments() already
			//	- CurlyBraceClose
		default:
			if tok == EOF && p.s.err != nil {
				return nil, p.s.err
			}
			if closeSection() {
				return m, nil
			}
			continue
		}

		// After this: A value or a map again
		tok, lit = p.scanIgnoreWSAndComments()
		switch tok {
		case QuotationMark:
			_, m[key], err = p.scanIdentSurroundedQuotationMark()
			if err != nil {
				return nil, err
			}
		case Ident:
			m[key] = lit
		case CurlyBraceOpen:
			open = append(open, section{m: make(map[string]any), key: key})

			// The default statement would also cover tokens like:
			//	- CurlyBraceClose
		default:
			if tok == EOF && p.s.err != nil {
				return nil, p.s.err
			}
			if closeSection() {
				return m, nil
			}
		}
	}
}

func (p *Parser) scanIdentSurroundedQuotationMark() (Token, string, error) {
	var buf bytes.Buffer
	escaped := false
	terminated := false
	for {
		tok, lit := p.scan(true)
		if tok == EOF && !terminated {
			if p.s.err != nil {
				return tok, "", p.s.err
			}
			return tok, "", ErrNotValidFormat
		}
		if tok == QuotationMark && !escaped {
			terminated = true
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

// VDF files can contain duplicates of keys, when this occurs we need to merge the existing map and the returned map
func mergeMap(m, r map[string]any, key string) map[string]any {
	if _, ok := m[key]; !ok {
		m[key] = r
	} else {
		for k, v := range r {
			if t, ok := m[key].(map[string]any); ok {
				t[k] = v
			}
		}
	}

	return m
}
