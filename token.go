package main

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/jkvatne/jkv/code"
)

type Token int

//goland:noinspection GoSnakeCaseUsage
const (
	TOK_UNDEF Token = iota
	TOK_PLUS
	TOK_PLUS_PLUS
	TOK_PLUS_ASSIGN
	TOK_MINUS
	TOK_MINUS_MINUS
	TOK_MINUS_ASGN
	TOK_MULT
	TOK_DIV
	TOK_MOD
	TOK_NUM
	TOK_STRING
	TOK_ID
	TOK_EOF
	TOK_LBRACE
	TOK_RBRACE
	TOK_LPAR
	TOK_RPAR
	TOK_LBRACK
	TOK_RBRACK
	TOK_COMMA
	TOK_ASSIGN
	TOK_GE
	TOK_GT
	TOK_LE
	TOK_LT
	TOK_EQ
	TOK_NE
	TOK_OR
	TOK_OR_ASGN
	TOK_LOG_OR
	TOK_AND
	TOK_AND_ASGN
	TOK_LOG_AND
	TOK_FUNC
	TOK_CONST
	TOK_IF
	TOK_ELSE
	TOK_FOR
	TOK_RETURN
	TOK_DIV_ASGN
	TOK_MULT_ASGN
	TOK_SEMICOLON
	TOK_COLON
	TOK_STRUCT
	TOK_QMARK
	TOK_DOT
	TOK_AT
	TOK_TYPE
	TOK_TRUE
	TOK_FALSE
	TOK_INVALID
	TOK_INV_MINUS
	TOK_INV_DIV
	TOK_INV_MOD
	TOK_NEW
	TOK_NOT
	TOK_LOOP
	TOK_BREAK
	TOK_CONTINUE
	TOK_FAIL
	TOK_XOR
	TOK_SHL
	TOK_SHR
	TOK_AND_NOT
	TOK_CHAR
	TOK_APPEND
	TOK_INV_SHL
	TOK_INV_SHR
	TOK_SYSCALL
	TOK_ONFAIL
	TOK_IMPORT
	TOK_PACKAGE
	TOK_AS
	TOK_PACKED
	TOK_ONCE
	TOK_SIZE
)

//goland:noinspection GoSnakeCaseUsage
var TokenNames = [...]string{
	TOK_UNDEF:       "UNDEF",
	TOK_PLUS:        "+",
	TOK_PLUS_PLUS:   "++",
	TOK_PLUS_ASSIGN: "+=",
	TOK_MINUS:       "-",
	TOK_MINUS_MINUS: "--",
	TOK_MINUS_ASGN:  "-=",
	TOK_MULT:        "*",
	TOK_DIV:         "/",
	TOK_MOD:         "%",
	TOK_NUM:         "int",
	TOK_STRING:      "string",
	TOK_ID:          "ID",
	TOK_EOF:         "EOF",
	TOK_LBRACE:      "{",
	TOK_RBRACE:      "}",
	TOK_LPAR:        "(",
	TOK_RPAR:        ")",
	TOK_LBRACK:      "[",
	TOK_RBRACK:      "]",
	TOK_COMMA:       ",",
	TOK_ASSIGN:      "=",
	TOK_GE:          ">=",
	TOK_GT:          ">",
	TOK_LE:          "<=",
	TOK_LT:          "<",
	TOK_EQ:          "==",
	TOK_NE:          "!=",
	TOK_OR:          "|",
	TOK_OR_ASGN:     "|=",
	TOK_LOG_OR:      "||",
	TOK_AND:         "&",
	TOK_AND_ASGN:    "&=",
	TOK_LOG_AND:     "&&",
	TOK_FUNC:        "FUNC",
	TOK_CONST:       "CONST",
	TOK_IF:          "if",
	TOK_ELSE:        "else",
	TOK_FOR:         "for",
	TOK_RETURN:      "return",
	TOK_DIV_ASGN:    "/=",
	TOK_MULT_ASGN:   "*=",
	TOK_SEMICOLON:   ";",
	TOK_COLON:       ":",
	TOK_STRUCT:      "struct",
	TOK_QMARK:       "?",
	TOK_DOT:         ".",
	TOK_AT:          "@", // Not used
	TOK_TYPE:        "type",
	TOK_TRUE:        "true",
	TOK_FALSE:       "false",
	TOK_INVALID:     "INVALID",
	TOK_INV_MINUS:   "INV_MINUS",
	TOK_INV_DIV:     "INV_DIV",
	TOK_INV_MOD:     "INV_MOD",
	TOK_NEW:         "NEW",
	TOK_NOT:         "NOT",
	TOK_LOOP:        "LOOP",
	TOK_BREAK:       "BREAK",
	TOK_CONTINUE:    "CONTINUE",
	TOK_FAIL:        "FAIL",
	TOK_XOR:         "XOR",
	TOK_SHL:         "SHL",
	TOK_SHR:         "SHR",
	TOK_AND_NOT:     "AND_NOT",
	TOK_CHAR:        "CHAR",
	TOK_APPEND:      "APPEND",
	TOK_INV_SHL:     "INV_SHL",
	TOK_INV_SHR:     "INV_SHR",
	TOK_SYSCALL:     "SYSCALL",
	TOK_ONFAIL:      "ONFAIL",
	TOK_IMPORT:      "IMPORT",
	TOK_PACKAGE:     "PACKAGE",
	TOK_AS:          "AS",
	TOK_PACKED:      "PACKED",
	TOK_ONCE:        "ONCE",
	TOK_SIZE:        "SIZE",
}

func isNum(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

func isHex(ch rune) bool {
	return ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F'
}

func isAlfa(ch rune) bool {
	return ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z'
}

func isNameChar(ch rune) bool {
	return isAlfa(ch) || isNum(ch) || ch == '@' || ch == '$' || ch == '~' ||
		ch == '#' || ch == '_'
}

func (t Token) Name() string {
	return TokenNames[t]
}

func (t Token) IsCompare() bool {
	return t == TOK_EQ || t == TOK_NE || t == TOK_GT || t == TOK_LE || t == TOK_LT || t == TOK_GE
}

func (t Token) IsArithmetic() bool {
	return t == TOK_PLUS || t == TOK_MINUS || t == TOK_DIV || t == TOK_MULT ||
		t == TOK_INV_DIV || t == TOK_INV_MINUS || t == TOK_MOD || t == TOK_INV_MOD ||
		t == TOK_AND || t == TOK_OR || t == TOK_XOR || t == TOK_SHL || t == TOK_SHR || t == TOK_AND_NOT ||
		t == TOK_INV_SHL || t == TOK_INV_SHR
}

func (t Token) IsLogic() bool {
	return t == TOK_AND || t == TOK_OR || t == TOK_AND_NOT
}

func isAlfaNum(ch rune) bool {
	return isNum(ch) || isAlfa(ch)
}

// nextChar will read one rune from the input stream
// s.ch1 is set to s.ch2, and the new rune will be put ins.ch2
func (s *State) nextChar() {
	n := 0
	s.ch1 = s.ch2
	if s.ch1 == '\n' {
		code.NextLineNum++
	}
	if s.p >= len(s.text) {
		s.ch2 = 1
		s.token = TOK_EOF
	} else {
		s.ch2, n = utf8.DecodeRune(s.text[s.p:])
		s.p += n
		for s.ch2 == 13 {
			s.ch2, n = utf8.DecodeRune(s.text[s.p:])
			s.p += n
		}
	}
}

func (s *State) CollectNextLine() {
	s.currentLine = s.tokenString + string(s.ch2)
	if s.ch2 == '\n' {
		return
	}
	i := s.p
	for {
		ch, n := utf8.DecodeRune(s.text[i:])
		i += n
		if ch == '\n' || i >= len(s.text) {
			break
		}
		if ch >= ' ' {
			s.currentLine += string(ch)
		}
	}
}

func eof(s *State) bool {
	return s.p > len(s.text)
}

func parseNumber(s *State) {
	var hasDp bool
	var hasExp bool
	var hasExpSgn bool
	var hex bool
	if s.ch1 == '0' && (s.ch2 == 'x' || s.ch2 == 'X') {
		s.nextChar()
		s.nextChar()
		hex = true
	}
	num := string(s.ch1)
	for {
		if isNum(s.ch2) || hex && isHex(s.ch2) {
			num = num + string(s.ch2)
		} else if s.ch2 == '.' && !hasDp {
			num = num + string(s.ch2)
			hasDp = true
		} else if s.ch2 == 'e' || s.ch2 == 'E' {
			num = num + string(s.ch2)
			hasExp = true
		} else if ((s.ch2 == '+') || (s.ch2 == '-')) && hasExp && !hasExpSgn {
			num = num + string(s.ch2)
			hasExpSgn = true
		} else {
			break
		}
		s.nextChar()
	}
	s.tokenString = num
	if hex {
		s.tokenString = "0x" + s.tokenString
	}
}

func (s *State) found(tokens ...Token) bool {
	for _, t := range tokens {
		if s.token == t {
			s.next()
			return true
		}
	}
	return false
}

func (s *State) next() {
	s.token = TOK_EOF
	for s.token == TOK_EOF {
		if eof(s) {
			break
		}
		code.LineNum = code.NextLineNum
		s.nextChar()
		for s.ch1 == '\n' || s.ch1 == ' ' || s.ch1 == '\t' {
			s.nextChar()
		}
		s.tokenString = string(s.ch1)
		switch {
		case s.ch1 == '!' && s.ch2 == '=':
			s.tokenString = "!="
			s.nextChar()
			s.token = TOK_NE
		case s.ch1 == '"':
			s.tokenString = ""
			for {
				s.nextChar()
				if s.ch1 == '"' || s.ch1 == 0 {
					break
				}
				if s.ch1 == '\\' && s.ch2 == '0' {
					s.tokenString += string(0)
					s.nextChar()
				}
				s.tokenString += string(s.ch1)
			}
			s.token = TOK_STRING
		case s.ch1 == '&' && s.ch2 == '&':
			s.nextChar()
			s.token = TOK_LOG_AND
			s.tokenString = "&&"
		case s.ch1 == '&' && s.ch2 == '^':
			s.nextChar()
			s.token = TOK_AND_NOT
			s.tokenString = "&^"
		case s.ch1 == '&':
			s.token = TOK_AND
			s.tokenString = "&"
		case s.ch1 == '(':
			s.token = TOK_LPAR
			s.tokenString = "("
		case s.ch1 == ')':
			s.token = TOK_RPAR
			s.tokenString = ")"
		case s.ch1 == '*' && s.ch2 == '=':
			s.nextChar()
			s.tokenString = "*="
			s.token = TOK_MULT_ASGN
		case s.ch1 == '*':
			s.token = TOK_MULT
			s.tokenString = "*"
		case s.ch1 == '%':
			s.token = TOK_MOD
			s.tokenString = "%"
		case s.ch1 == '+' && s.ch2 == '+':
			s.nextChar()
			s.token = TOK_PLUS_PLUS
			s.tokenString = "++"
		case s.ch1 == '+' && s.ch2 == '=':
			s.nextChar()
			s.tokenString = "+="
			s.token = TOK_PLUS_ASSIGN
		case s.ch1 == '+':
			s.token = TOK_PLUS
			s.tokenString = "+"
		case s.ch1 == '!':
			s.token = TOK_NOT
		case s.ch1 == ',':
			s.token = TOK_COMMA
		// case s.ch1 == '-' && isNum(s.ch2):
		//	s.ch1, s.ch2 = parseNumber(s, s.ch1, s.ch2)
		case s.ch1 == '-' && s.ch2 == '-':
			s.nextChar()
			s.tokenString = "--"
			s.token = TOK_MINUS_MINUS
		case s.ch1 == '-' && s.ch2 == '=':
			s.nextChar()
			s.token = TOK_MINUS_ASGN
			s.tokenString = "-="
		case s.ch1 == '-':
			s.token = TOK_MINUS
		case s.ch1 == '\'':
			s.nextChar()
			s.token = TOK_CHAR
			if s.ch1 == 0x5C { // Backslash
				s.nextChar()
				if s.ch1 == 'n' {
					s.ch1 = 0x0A
					s.tokenString = "10"
				} else if s.ch1 == 'r' {
					s.ch1 = 0x0D
					s.tokenString = "13"
				} else if s.ch1 == 't' {
					s.ch1 = 0x09
					s.tokenString = "9"
				} else {
					panic("Invalid escaped character, only \\n, \\r and \\t are allowed")
				}
			} else {
				s.tokenString = strconv.Itoa(int(s.ch1))
			}
			// s.ConstValue.Bits = uint64(s.ch1)
			// s.ConstValue.Pt = code.TYP_RUNE
			s.nextChar()
		case s.ch1 == '.':
			s.token = TOK_DOT
		case s.ch1 == '/' && s.ch2 == '/':
			// Skip comment
			for s.ch1 != '\n' && s.ch1 != 0 {
				s.nextChar()
			}
			continue
		case s.ch1 == '/' && s.ch2 == '*':
			// Skip /* */ comment
			s.CommentLevel = 1
			for s.ch1 != 0 && s.CommentLevel > 0 {
				s.nextChar()
				if s.ch1 == '/' && s.ch2 == '*' {
					s.CommentLevel++
				} else if s.ch1 == '*' && s.ch2 == '/' {
					s.CommentLevel--
				}
			}
			s.nextChar()
			continue
		case s.ch1 == '/' && s.ch2 == '=':
			s.nextChar()
			s.tokenString = "/="
			s.token = TOK_DIV_ASGN
		case s.ch1 == '/':
			s.tokenString = "/"
			s.token = TOK_DIV
		case isNum(s.ch1):
			parseNumber(s)
			s.token = TOK_NUM
		case s.ch1 == ':':
			s.tokenString = ":"
			s.token = TOK_COLON
		case s.ch1 == ';':
			s.tokenString = ";"
			s.token = TOK_SEMICOLON
			continue
		case s.ch1 == '<' && s.ch2 == '=':
			s.tokenString = "<="
			s.nextChar()
			s.token = TOK_LE
		case s.ch1 == '<' && s.ch2 == '<':
			s.tokenString = "<<"
			s.nextChar()
			s.token = TOK_SHL
		case s.ch1 == '<':
			s.token = TOK_LT
			s.tokenString = "<"
		case s.ch1 == '=' && s.ch2 == '=':
			s.tokenString = "=="
			s.nextChar()
			s.token = TOK_EQ
		case s.ch1 == '=':
			s.tokenString = "="
			s.token = TOK_ASSIGN
		case s.ch1 == '>' && s.ch2 == '=':
			s.nextChar()
			s.tokenString = ">="
			s.token = TOK_GE
		case s.ch1 == '>' && s.ch2 == '>':
			s.nextChar()
			s.tokenString = ">>"
			s.token = TOK_SHR
		case s.ch1 == '>':
			s.tokenString = ">"
			s.token = TOK_GT
		case s.ch1 == '?':
			s.tokenString = "?"
			s.token = TOK_QMARK
		case isAlfa(s.ch1):
			s.tokenString = string(s.ch1)
			for isNameChar(s.ch2) {
				s.nextChar()
				s.tokenString += string(s.ch1)
			}
			s.token = TOK_ID
			switch s.tokenString {
			case "func":
				s.token = TOK_FUNC
			case "callback":
				s.token = TOK_FUNC
			case "true":
				s.token = TOK_TRUE
			case "false":
				s.token = TOK_FALSE
			case "if":
				s.token = TOK_IF
			case "for":
				s.token = TOK_FOR
			case "else":
				s.token = TOK_ELSE
			case "import":
				s.token = TOK_IMPORT
			case "package":
				s.token = TOK_PACKAGE
			case "as":
				s.token = TOK_AS
			case "const":
				s.token = TOK_CONST
			case "once":
				s.token = TOK_ONCE
			case "return":
				s.token = TOK_RETURN
			case "type":
				s.token = TOK_TYPE
			case "struct":
				s.token = TOK_STRUCT
			case "new":
				s.token = TOK_NEW
			case "loop":
				s.token = TOK_LOOP
			case "continue":
				s.token = TOK_CONTINUE
			case "break":
				s.token = TOK_BREAK
			case "fail":
				s.token = TOK_FAIL
			case "append":
				s.token = TOK_APPEND
			case "call":
				s.token = TOK_SYSCALL
			case "onfail":
				s.token = TOK_ONFAIL
			case "or":
				s.token = TOK_ONFAIL
			case "packed":
				s.token = TOK_PACKED
			}
		case s.ch1 == '[':
			s.token = TOK_LBRACK
			s.tokenString = "["
		case s.ch1 == ']':
			s.tokenString = "]"
			s.token = TOK_RBRACK
		case s.ch1 == '{':
			s.token = TOK_LBRACE
		case s.ch1 == '|' && s.ch2 == '|':
			s.nextChar()
			s.token = TOK_LOG_OR
			s.tokenString = "||"
		case s.ch1 == '|':
			s.token = TOK_OR
			s.tokenString = "|"
		case s.ch1 == '^':
			s.token = TOK_XOR
			s.tokenString = "^"
		case s.ch1 == '}':
			s.token = TOK_RBRACE
			s.tokenString = "}"
		case s.ch1 == 1:
			s.token = TOK_EOF
			s.tokenString = "EOF"
		default:
			panic("Unknown character " + s.tokenString)
		}
		break
	}
}

func Expect(s *State, token Token) error {
	if s.token != token {
		return fmt.Errorf("expected token '%s' but got '%s'", token.Name(), s.tokenString)
	}
	s.next()
	return nil
}
